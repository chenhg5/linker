package daemon

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/sysproxy"
)

type nopProxy struct{}

func (nopProxy) Enable(string, int) error      { return nil }
func (nopProxy) Disable() error                { return nil }
func (nopProxy) Get() (sysproxy.Status, error) { return sysproxy.Status{}, nil }

type nopCore struct{ core.Core }

func (nopCore) Name() string    { return "nop" }
func (nopCore) Version() string { return "0" }
func (nopCore) Running() bool   { return false }

func TestDefaultProfileAvoidsBusyPort(t *testing.T) {
	// Occupy the first default port if we can; if it is already busy (as on
	// many developer machines) the test still holds.
	if l, err := net.Listen("tcp", "127.0.0.1:7890"); err == nil {
		defer l.Close()
	}
	s, err := New(Config{Home: t.TempDir(), Core: nopCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	if s.prof.Listen == "127.0.0.1:7890" || !strings.HasPrefix(s.prof.Listen, "127.0.0.1:789") {
		t.Fatalf("listen = %s, want a free port in 7891-7899", s.prof.Listen)
	}
}

func TestTrafficSamplingAndReset(t *testing.T) {
	var tr trafficState
	start := time.Now()
	tr.add(start, 0, 0)
	tr.add(start.Add(time.Second), 100, 1000)
	if tr.upBPS != 100 || tr.downBPS != 1000 || len(tr.history) != 2 {
		t.Fatalf("rates = %d/%d history %d", tr.upBPS, tr.downBPS, len(tr.history))
	}
	// Counters going backwards (core restarted) must not give negative rates.
	tr.add(start.Add(2*time.Second), 10, 10)
	if tr.upBPS != 0 || tr.downBPS != 0 {
		t.Fatalf("after restart: %d/%d", tr.upBPS, tr.downBPS)
	}
	for i := 0; i < 2*historyLen; i++ {
		tr.add(start.Add(time.Duration(3+i)*time.Second), 10, 10)
	}
	if len(tr.history) != historyLen {
		t.Fatalf("history = %d", len(tr.history))
	}
	tr.reset() // used to crash: the reset replaced the held mutex
	tr.reset()
	if tr.upTotal != 0 || tr.history != nil {
		t.Fatal("reset did not clear")
	}
}

func TestSamplerWithStoppedCore(t *testing.T) {
	s, err := New(Config{Home: t.TempDir(), Core: nopCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	s.SampleTraffic(ctx) // must survive several ticks with the core stopped
	if tr := s.Traffic(); tr.Running {
		t.Fatalf("traffic = %+v", tr)
	}
}

func TestAppTrackerSkipsLinkerItself(t *testing.T) {
	a := appTracker{self: "/Applications/Linker.app/Contents/MacOS/linker-app"}
	a.observe([]core.Connection{
		{Process: "/Applications/Linker.app/Contents/MacOS/linker-app", Host: "google.com"},
		{Process: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", Host: "youtube.com", Chain: []string{"Proxy", "Tokyo"}},
		{Host: "no-process.test"},
	}, time.Now())
	if len(a.apps) != 1 {
		t.Fatalf("apps = %+v", a.apps)
	}
	for _, info := range a.apps {
		if info.Name != "Google Chrome" || info.Via != "Tokyo" || info.Match != "Google Chrome" {
			t.Fatalf("app = %+v", info)
		}
	}
}

func TestParseTraceAndRegionCache(t *testing.T) {
	c, ip := parseTrace([]byte("fl=123\nh=www.cloudflare.com\nip=203.0.113.7\nts=1\nloc=us\nwarp=off\n"))
	if c != "US" || ip != "203.0.113.7" {
		t.Fatalf("got %q %q", c, ip)
	}
	var rc regionCache
	path := t.TempDir() + "/regions.json"
	rc.load(path)
	now := time.Now()
	rc.put("A", api.Region{Country: "JP", CheckedAt: now})
	rc.put("B", api.Region{Error: "timeout", CheckedAt: now})
	if !rc.fresh("A", now) || rc.fresh("B", now) || rc.fresh("A", now.Add(25*time.Hour)) {
		t.Fatal("freshness wrong")
	}
	var again regionCache
	again.load(path)
	if again.get()["A"].Country != "JP" {
		t.Fatal("cache not persisted")
	}
}

func TestParseProbeIPInfo(t *testing.T) {
	r := parseProbe([]byte(`{"ip":"203.0.113.7","city":"Los Angeles","region":"California","country":"US","org":"AS906 DMIT"}`))
	if r.Country != "US" || r.City != "Los Angeles" || r.Area != "California" || r.Org != "AS906 DMIT" || r.IP != "203.0.113.7" {
		t.Fatalf("got %+v", r)
	}
	sb := parseProbe([]byte(`{"organization":"Chunghwa Telecom","city":"Taipei","region":"Taipei City","ip":"36.227.200.107","country":"Taiwan","country_code":"TW"}`))
	if sb.Country != "TW" || sb.City != "Taipei" || sb.Org != "Chunghwa Telecom" {
		t.Fatalf("ip.sb: %+v", sb)
	}
	if r := parseProbe([]byte("ip=1.2.3.4\nloc=TW\n")); r.Country != "TW" || r.City != "" {
		t.Fatalf("trace: %+v", r)
	}
}

// probeCore answers region probes from a table keyed by URL.
type probeCore struct {
	nopCore
	answers map[string]string // url -> body; missing means the fetch fails
}

func (probeCore) Running() bool { return true }
func (c probeCore) Fetch(_ context.Context, _, url string) ([]byte, error) {
	if b, ok := c.answers[url]; ok {
		return []byte(b), nil
	}
	return nil, context.DeadlineExceeded
}

func TestLocateNodesNeverInventsCity(t *testing.T) {
	cases := []struct {
		name    string
		answers map[string]string
		want    api.Region
	}{
		{"ipinfo", map[string]string{DefaultTraceURL: `{"ip":"203.0.113.7","city":"Los Angeles","country":"US"}`},
			api.Region{Country: "US", City: "Los Angeles", IP: "203.0.113.7"}},
		{"ip.sb after ipinfo fails", map[string]string{FallbackTraceURLs[0]: `{"city":"Taipei","country_code":"TW"}`},
			api.Region{Country: "TW", City: "Taipei"}},
		{"country only", map[string]string{DefaultTraceURL: `{"city":"Somewhere"}`, FallbackTraceURLs[1]: "loc=JP\nip=1.2.3.4\n"},
			api.Region{Country: "JP", IP: "1.2.3.4"}},
		{"city but no country anywhere", map[string]string{DefaultTraceURL: `{"city":"Somewhere"}`},
			api.Region{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := New(Config{Home: t.TempDir(), Core: probeCore{answers: tc.answers}, SystemProxy: nopProxy{}})
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.LocateNodes(context.Background(), []string{"n"}, true)
			if err != nil {
				t.Fatal(err)
			}
			r := got["n"]
			if r.Country != tc.want.Country || r.City != tc.want.City || r.IP != tc.want.IP {
				t.Fatalf("got %+v, want %+v", r, tc.want)
			}
			if (tc.want.Country == "") != (r.Error != "") {
				t.Fatalf("error = %q", r.Error)
			}
		})
	}
}

func TestAppsMergeHelpersAndIconGuard(t *testing.T) {
	s, err := New(Config{Home: t.TempDir(), Core: nopCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	main := "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"
	helper := "/Applications/ChatGPT.app/Contents/Frameworks/Helper.app/Contents/MacOS/ChatGPT Helper"
	s.apps.observe([]core.Connection{{Process: helper, Host: "chatgpt.com", Chain: []string{"Proxy", "TW"}}}, now.Add(time.Second))
	s.apps.observe([]core.Connection{{Process: main, Host: "chat.openai.com", Chain: []string{"Proxy", "US"}}}, now)
	s.apps.observe([]core.Connection{{Process: "/Users/me/.local/bin/myco"}, {Process: "/Applications/myco.app/Contents/MacOS/myco-app"}}, now.Add(-time.Second))
	s.prof.Rules = append([]string{"PROCESS-NAME,ChatGPT Helper,DIRECT"}, s.prof.Rules...)
	got := s.Apps().Apps
	if len(got) != 2 {
		t.Fatalf("got %d rows, want ChatGPT and one myco: %+v", len(got), got)
	}
	a, m := got[0], got[1]
	if a.Name != "ChatGPT" || a.Path != main || a.Match != "ChatGPT" || a.LastHost != "chatgpt.com" || a.Via != "TW" {
		t.Fatalf("merged row = %+v", a)
	}
	if strings.Join(a.Matches, ",") != "ChatGPT,ChatGPT Helper" || a.Rule != "DIRECT" {
		t.Fatalf("matches %v rule %q: a helper's rule is the app's rule", a.Matches, a.Rule)
	}
	if m.Name != "myco" || !strings.Contains(m.Path, "myco.app/") || strings.Join(m.Matches, ",") != "myco,myco-app" {
		t.Fatalf("myco row = %+v (want the .app path, for its icon)", m)
	}
	if _, err := s.AppIcon("/etc/passwd"); err == nil {
		t.Fatal("icon for a path that is not a recent app")
	}
}

// fakeCore starts and stops without running anything.
type fakeCore struct {
	nopCore
	on *bool
}

func (c fakeCore) Check([]byte) error               { return nil }
func (c fakeCore) Start([]byte) error               { *c.on = true; return nil }
func (c fakeCore) Stop() error                      { *c.on = false; return nil }
func (c fakeCore) Running() bool                    { return *c.on }
func (fakeCore) Groups() ([]core.GroupState, error) { return nil, nil }

type countProxy struct {
	nopProxy
	on *bool
}

func (p countProxy) Enable(string, int) error { *p.on = true; return nil }
func (p countProxy) Disable() error           { *p.on = false; return nil }

func TestQuitAndRelaunchKeepsSystemProxy(t *testing.T) {
	home := t.TempDir()
	var coreOn, proxyOn bool
	open := func() *Service {
		s, err := New(Config{Home: home, Core: fakeCore{on: &coreOn}, SystemProxy: countProxy{on: &proxyOn}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if _, err := s.Start(api.StartRequest{SystemProxy: true}); err != nil {
		t.Fatal(err)
	}
	s.Shutdown() // quitting the app
	if coreOn || proxyOn {
		t.Fatal("quit should stop the core and restore the OS proxy")
	}
	if err := open().Resume(); err != nil { // launching it again
		t.Fatal(err)
	}
	if !coreOn || !proxyOn {
		t.Fatalf("after relaunch core=%v proxy=%v, want both on", coreOn, proxyOn)
	}

	// Without the system proxy, relaunch must not turn it on.
	s = open()
	if _, err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	s.Shutdown()
	if err := open().Resume(); err != nil {
		t.Fatal(err)
	}
	if !coreOn || proxyOn {
		t.Fatalf("after relaunch core=%v proxy=%v, want core only", coreOn, proxyOn)
	}
}

func TestRouteApp(t *testing.T) {
	var on bool
	s, err := New(Config{Home: t.TempDir(), Core: fakeCore{on: &on}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	s.apps.observe([]core.Connection{
		{Process: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
		{Process: "/Applications/ChatGPT.app/Contents/Frameworks/H.app/Contents/MacOS/ChatGPT Helper"},
	}, time.Now())
	route := func(via string) api.AppInfo {
		t.Helper()
		if _, err := s.RouteApp(api.AppRoute{Name: "ChatGPT", Via: via}); err != nil {
			t.Fatalf("via %s: %v", via, err)
		}
		return s.Apps().Apps[0]
	}
	countRules := func() (n int) {
		for _, l := range s.prof.Rules {
			if strings.HasPrefix(l, "PROCESS-NAME,ChatGPT") {
				n++
			}
		}
		return n
	}
	if a := route("us"); a.Route != "US" || a.Rule != "Auto US" || countRules() != 2 {
		t.Fatalf("US: route %q rule %q, %d rules", a.Route, a.Rule, countRules())
	}
	if a := route("auto"); a.Route != "auto" || countRules() != 2 {
		t.Fatalf("auto: route %q, %d rules", a.Route, countRules())
	}
	if a := route("US"); a.Rule != "Auto US" {
		t.Fatalf("second US choice made another group: %q", a.Rule)
	}
	if a := route("direct"); a.Route != "direct" {
		t.Fatalf("direct: %q", a.Route)
	}
	if a := route("follow"); a.Route != "follow" || countRules() != 0 {
		t.Fatalf("follow: route %q, %d rules", a.Route, countRules())
	}
	groups := 0
	for _, g := range s.prof.Groups {
		if strings.HasPrefix(g.Name, "Auto") {
			groups++
		}
	}
	if groups != 2 {
		t.Fatalf("%d Auto groups, want 2 (all nodes, US)", groups)
	}
	if _, err := s.RouteApp(api.AppRoute{Name: "ChatGPT", Via: "moon"}); err == nil {
		t.Fatal("bad route accepted")
	}
}
