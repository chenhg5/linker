package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

const pickedProfile = `mode: rule
listen: 127.0.0.1:27994
proxies:
  - {name: hk, type: socks, server: 10.0.0.1, port: 1080}
  - {name: jp, type: socks, server: 10.0.0.2, port: 1080}
  - {name: us, type: socks, server: 10.0.0.3, port: 1080}
groups:
  - {name: Auto, type: url-test, proxies: [hk, jp, us]}
  - {name: Proxy, type: select, proxies: [Auto, hk, jp, us, DIRECT]}
  - {name: Work, type: select, proxies: [hk, jp]}
  - {name: Quick, type: select, pick: speed, proxies: [hk, jp]}
rules:
  - MATCH,Proxy
`

// pickedCore is a running core with chosen groups, closed connections and
// latency results (ms; 0 or missing fails) set by the test.
type pickedCore struct {
	*histCore
	groups   []core.GroupState
	ms       map[string]int
	tested   []string
	selected map[string]string
}

func (c *pickedCore) Groups() ([]core.GroupState, error) { return c.groups, nil }
func (c *pickedCore) Select(g, m string) error {
	c.selected[g] = m
	return nil
}
func (c *pickedCore) Test(_ context.Context, names []string, _ string, _ time.Duration) ([]core.Delay, error) {
	c.tested = names
	var out []core.Delay
	for _, n := range names {
		if ms := c.ms[n]; ms > 0 {
			out = append(out, core.Delay{Name: n, MS: ms})
		} else {
			out = append(out, core.Delay{Name: n, Error: "i/o timeout"})
		}
	}
	return out, nil
}

// lineTest plays connections to the service, two seconds at a time.
type lineTest struct {
	t   *testing.T
	s   *Service
	c   *pickedCore
	now time.Time
	n   int
}

func newLineTest(t *testing.T) *lineTest {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(pickedProfile), 0o600); err != nil {
		t.Fatal(err)
	}
	on := true
	c := &pickedCore{histCore: &histCore{fakeCore: fakeCore{on: &on}, epoch: 1}, ms: map[string]int{}, selected: map[string]string{}}
	c.pick("Proxy", "hk")
	s, err := New(Config{Home: home, Core: c, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	s.readNeighbors = func() (map[netip.Addr]string, error) { return map[netip.Addr]string{}, nil }
	return &lineTest{t: t, s: s, c: c, now: time.Now()}
}

func (c *pickedCore) pick(group, member string) {
	now := map[string]string{"Proxy": "Auto", "Work": "jp", "Quick": "jp"}
	for _, g := range c.groups {
		now[g.Name] = g.Selected
	}
	now[group] = member
	c.groups = []core.GroupState{{Name: "Auto", Type: "url-test", Selected: "hk"}}
	for _, n := range []string{"Proxy", "Work", "Quick"} {
		c.groups = append(c.groups, core.GroupState{Name: n, Type: "select", Selected: now[n]})
	}
}

// ended adds a closed connection that took the last 4 seconds.
func (l *lineTest) ended(host string, down int64, code string, chain ...string) {
	l.n++
	c := core.Connection{ID: fmt.Sprint(l.n), Network: "tcp", Host: host, Chain: chain, Upload: 500, Download: down, ErrorCode: code,
		Start: l.now.Add(-4 * time.Second), End: l.now}
	if chain[len(chain)-1] == "DIRECT" {
		c.DestIP = host
	}
	l.c.closed = append(l.c.closed, c)
}

// look is one round of TrackRequests.
func (l *lineTest) look() {
	l.s.sampleUsage(l.now)
	l.s.checkLines()
	l.now = l.now.Add(2 * time.Second)
}

// fail plays n rounds: each a connection to another site that fails
// through chain, and, with others, one that works directly.
func (l *lineTest) fail(n int, others bool, chain ...string) {
	for i := range n {
		if others {
			l.ended("203.0.113.9", 900, "", "DIRECT")
		}
		l.ended(fmt.Sprintf("www.site%d.example", i%4), 0, api.ReasonConnTimeout, chain...)
		l.look()
	}
}

func (l *lineTest) told(want ...string) {
	l.t.Helper()
	got := []string{}
	for _, e := range l.s.Events(0).Events {
		if e.Code == api.EvSelectedDown {
			got = append(got, e.Args["group"]+"/"+e.Args["node"])
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(append([]string{}, want...)) {
		l.t.Fatalf("told %v, want %v", got, want)
	}
}

func TestSelectedLineDownIsToldOnce(t *testing.T) {
	l := newLineTest(t)
	l.fail(10, true, "Proxy", "hk")
	l.told() // 18 seconds: too soon
	l.fail(2, true, "Proxy", "hk")
	l.told("Proxy/hk")
	n := l.s.Notifications(0).Recent
	if len(n) != 1 || n[0].Category != api.NoteLine || n[0].Args["group"] != "Proxy" || n[0].Args["node"] != "hk" {
		t.Fatalf("notifications %+v", n)
	}
	if len(l.c.tested) != 0 || len(l.c.selected) != 0 {
		t.Fatalf("Linker tested %v and moved %v by itself", l.c.tested, l.c.selected)
	}
	l.fail(40, true, "Proxy", "hk")
	l.told("Proxy/hk") // not again while it is down
	l.ended("www.site1.example", 2000, "", "Proxy", "hk")
	l.look()
	for range 3 {
		l.ended("203.0.113.9", 900, "", "DIRECT")
		l.look()
	}
	l.fail(14, true, "Proxy", "hk")
	l.told("Proxy/hk", "Proxy/hk") // it had answered
}

func TestSelectedLineDownNeedsProof(t *testing.T) {
	for name, play := range map[string]func(l *lineTest){
		"offline":                     func(l *lineTest) { l.fail(30, false, "Proxy", "hk") },
		"an automatic group's line":   func(l *lineTest) { l.fail(30, true, "Proxy", "Auto", "hk") },
		"a group that picks by speed": func(l *lineTest) { l.fail(30, true, "Quick", "jp") },
		"the group moved on":          func(l *lineTest) { l.fail(30, true, "Work", "hk") },
		"a direct connection":         func(l *lineTest) { l.fail(30, true, "Proxy", "DIRECT") },
		"one site only": func(l *lineTest) {
			for range 30 {
				l.ended("203.0.113.9", 900, "", "DIRECT")
				l.ended("api.one.example", 0, api.ReasonConnClosed, "Proxy", "hk")
				l.look()
			}
		},
		"other sites work": func(l *lineTest) {
			for range 10 {
				l.fail(3, true, "Proxy", "hk")
				l.ended("www.ok.example", 100, "", "Proxy", "hk")
				l.look()
			}
		},
		"only the LAN answers": func(l *lineTest) {
			for range 30 {
				l.ended("192.168.1.1", 900, "", "DIRECT")
				l.fail(1, false, "Proxy", "hk")
			}
		},
		"the computer slept or changed networks": func(l *lineTest) {
			l.s.clock = func() time.Time { return l.now }
			for range 5 {
				l.fail(8, true, "Proxy", "hk")
				l.s.resetCoreNetwork("the network changed")
			}
		},
		"the core stopped in between": func(l *lineTest) {
			for range 5 {
				l.fail(8, true, "Proxy", "hk")
				*l.c.on = false
				l.s.lines.reset(l.now)
				*l.c.on = true
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLineTest(t)
			play(l)
			l.told()
		})
	}
}

// A server that drops everything leaves connections open after the app
// gave up: each counts once.
func TestSelectedLineDownWithOpenConnections(t *testing.T) {
	l := newLineTest(t)
	add := func(i int) {
		l.c.open = append(l.c.open, core.Connection{ID: fmt.Sprint("open", i), Network: "tcp", Host: fmt.Sprintf("www.o%d.example", i),
			Chain: []string{"Proxy", "hk"}, Upload: 500, Start: l.now})
	}
	round := func(n int) {
		for range n {
			l.ended("203.0.113.9", 900, "", "DIRECT")
			l.look()
		}
	}
	for i := range 4 {
		add(i)
	}
	round(30)
	l.told() // four, however long they stay
	// Closing one that counted does not count again.
	c := l.c.open[0]
	c.End = l.now
	l.c.open, l.c.closed = l.c.open[1:], append(l.c.closed, c)
	round(5)
	l.told()
	add(9)
	round(4)
	l.told()
	round(3)
	l.told("Proxy/hk")
}

// Another line that answers proves the network works too, and the main
// group is the one to move when several are on the line.
func TestSelectedLineDownNamesTheMainGroup(t *testing.T) {
	l := newLineTest(t)
	l.c.pick("Work", "hk")
	for i := range 15 {
		l.ended("www.other.example", 900, "", "Quick", "jp")
		l.ended(fmt.Sprintf("www.a%d.example", i%4), 0, "", "Work", "hk")
		if i%3 == 0 {
			l.ended("www.b.example", 0, api.ReasonConnRefused, "Proxy", "hk")
		}
		l.look()
	}
	l.told("Proxy/hk")
}

func TestConnFailed(t *testing.T) {
	at := time.Now()
	for _, c := range []struct {
		name string
		conn core.Connection
		took time.Duration
		want bool
	}{
		{"timeout", core.Connection{ErrorCode: api.ReasonConnTimeout}, time.Second, true},
		{"no reply", core.Connection{Upload: 500}, 5 * time.Second, true},
		{"dropped at once", core.Connection{Upload: 500}, time.Second, false},
		{"cancelled at once", core.Connection{ErrorCode: api.ReasonConnFailed}, time.Second, false},
		{"nothing sent", core.Connection{}, time.Minute, false},
		{"answered, then reset", core.Connection{Download: 10, ErrorCode: api.ReasonConnClosed}, time.Second, false},
		{"IPv6 is off", core.Connection{ErrorCode: api.ReasonConnIPv6Off}, time.Second, false},
	} {
		c.conn.Network, c.conn.Start, c.conn.End = "tcp", at, at.Add(c.took)
		if got := connFailed(c.conn); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
		c.conn.Network = "udp"
		if connFailed(c.conn) {
			t.Errorf("%s over UDP counts", c.name)
		}
	}
}

func TestSelectFastest(t *testing.T) {
	l := newLineTest(t)
	fastest := api.SelectRequest{Group: "Proxy", Fastest: true}
	pick := func(req api.SelectRequest) (api.Change, error) { return l.s.SelectFastest(context.Background(), req) }

	_, err := pick(fastest)
	var e *api.Error
	if !errors.As(err, &e) || e.Code != api.CodeUnavailable || e.ReasonCode != api.ReasonGroupNoAnswer || len(l.c.selected) != 0 {
		t.Fatalf("nothing answers: %v, moved %v", err, l.c.selected)
	}
	l.c.ms = map[string]int{"Auto": 50, "jp": 90, "us": 60}
	dry := fastest
	dry.DryRun = true
	if ch, err := pick(dry); err != nil || ch.SummaryArgs["member"] != "us" || !ch.DryRun || len(l.c.selected) != 0 {
		t.Fatalf("dry run: %+v, %v, moved %v", ch, err, l.c.selected)
	}
	// A line before the automatic group, and never DIRECT.
	ch, err := pick(fastest)
	if err != nil || ch.SummaryArgs["member"] != "us" || l.c.selected["Proxy"] != "us" || l.s.st.Selected["Proxy"] != "us" {
		t.Fatalf("%+v, %v, moved %v", ch, err, l.c.selected)
	}
	if fmt.Sprint(l.c.tested) != "[Auto hk jp us]" {
		t.Fatalf("tested %v", l.c.tested)
	}
	l.c.ms = map[string]int{"Auto": 50}
	if _, err := pick(fastest); err != nil || l.c.selected["Proxy"] != "Auto" {
		t.Fatalf("only the group answers: %v, moved %v", err, l.c.selected)
	}
	for name, req := range map[string]api.SelectRequest{
		"with a member":      {Group: "Proxy", Member: "jp", Fastest: true},
		"an automatic group": {Group: "Auto", Fastest: true},
		"no such group":      {Group: "Nope", Fastest: true},
	} {
		if _, err := pick(req); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
