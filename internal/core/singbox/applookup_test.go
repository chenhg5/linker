package singbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// appRouter wraps the router tun.NewInbound is given: a new signature
// stops the build here.
var _ func(context.Context, adapter.Router, log.ContextLogger, string, option.TunInboundOptions) (adapter.Inbound, error) = tun.NewInbound

// fakeTable is a TCP table for tests.
type fakeTable struct {
	mu    sync.Mutex
	rows  []tcpRow
	err   error
	reads int
}

func (f *fakeTable) read(each func(tcpRow)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	for _, r := range f.rows {
		each(r)
	}
	return f.err
}

func (f *fakeTable) set(rows ...tcpRow) {
	f.mu.Lock()
	f.rows = rows
	f.mu.Unlock()
}

func (f *fakeTable) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func fakePath(pid uint32) string {
	if pid == 99 {
		return "" // a process that may not be opened
	}
	return fmt.Sprintf(`C:\app%d.exe`, pid)
}

func connKey(port uint16) appKey {
	return appKey{netip.AddrPortFrom(netip.MustParseAddr("172.19.0.1"), port), netip.MustParseAddrPort("203.0.113.9:443")}
}

func rowFor(k appKey, pid uint32) tcpRow { return tcpRow{local: k.src, remote: k.dst, pid: pid} }

func fakeLookup(f *fakeTable) *appLookup {
	l := newAppLookupWith(f.read, fakePath)
	l.own = []netip.Addr{netip.MustParseAddr("172.19.0.1")}
	return l
}

func TestAppLookupAnswers(t *testing.T) {
	f := &fakeTable{}
	l := fakeLookup(f)
	a, closed, hidden, reused := connKey(1000), connKey(1001), connKey(1002), connKey(1003)
	other := reused
	other.dst = netip.MustParseAddrPort("198.51.100.1:80")
	f.set(rowFor(a, 0), rowFor(a, 7), rowFor(closed, 0), rowFor(hidden, 99), rowFor(other, 8))
	for _, c := range []struct {
		name  string
		key   appKey
		want  string
		reads int // at the SYN, and again when routed if it found nothing
	}{
		{"an app", a, `C:\app7.exe`, 1},
		{"already closed", closed, "", 2},
		{"a process that may not be opened", hidden, "", 1},
		{"its port is another app's by now", reused, "", 2},
		{"not in the table", connKey(1004), "", 2},
	} {
		before := f.count()
		for _, o := range []*adapter.ConnectionOwner{l.opened(c.key), l.owner(c.key)} {
			if c.reads == 2 {
				if o != nil {
					t.Errorf("%s: got %+v, want it left to sing-box", c.name, o)
				}
			} else if o == nil || o.ProcessPath != c.want || o.UserId != -1 {
				t.Errorf("%s: got %+v, want path %q", c.name, o, c.want)
			}
		}
		if n := f.count() - before; n != c.reads {
			t.Errorf("%s: %d reads, want %d", c.name, n, c.reads)
		}
	}
	// A connection sing-box routes without the check first.
	if o := l.owner(a); o == nil || o.ProcessID != 7 {
		t.Errorf("not opened first: %+v", o)
	}
	f.err = errors.New("no table")
	if l.opened(a) != nil || l.owner(a) != nil {
		t.Error("a failed read must leave the lookup to sing-box")
	}
	if len(l.answers) != 0 {
		t.Errorf("%d answers left behind", len(l.answers))
	}
}

// An answer nobody came for is not given to a later connection with the same
// addresses, and does not stay.
func TestAppLookupReusedAddresses(t *testing.T) {
	f := &fakeTable{}
	l := fakeLookup(f)
	now := time.Now()
	l.now = func() time.Time { return now }
	k := connKey(1000)
	f.set(rowFor(k, 7))
	l.opened(k)
	f.set(rowFor(k, 8))
	l.opened(k)
	if o := l.owner(k); o == nil || o.ProcessID != 8 {
		t.Errorf("a new SYN: got %+v, want app 8", o)
	}
	l.opened(k)
	f.set(rowFor(k, 9))
	now = now.Add(appAnswerTTL + time.Second)
	if o := l.owner(k); o == nil || o.ProcessID != 9 {
		t.Errorf("after the answer went stale: got %+v, want app 9", o)
	}
	l.opened(k)
	now = now.Add(appAnswerTTL + time.Second)
	l.opened(connKey(1))
	if len(l.answers) != 0 {
		t.Errorf("%d old answers kept", len(l.answers))
	}
}

func TestAppLookupBounded(t *testing.T) {
	f := &fakeTable{}
	l := fakeLookup(f)
	for p := range appAnswersMax + 10 {
		k := connKey(uint16(p + 1))
		f.set(rowFor(k, 7))
		l.opened(k)
	}
	if len(l.answers) != appAnswersMax {
		t.Errorf("%d answers, want %d", len(l.answers), appAnswersMax)
	}
	if o := l.owner(connKey(appAnswersMax + 10)); o == nil || o.ProcessID != 7 {
		t.Errorf("beyond the bound: %+v", o)
	}
}

func TestAppLookupSwitchedOff(t *testing.T) {
	t.Setenv("LINKER_SHARED_APP_LOOKUP", "off")
	if newAppLookup() != nil {
		t.Error("in use although it is switched off")
	}
}

// seen is a tracker that hands on what the router knew.
type seen struct {
	appCounter // for the methods not used here
	md         chan adapter.InboundContext
}

func (s seen) RoutedConnection(_ context.Context, c net.Conn, md adapter.InboundContext, _ adapter.Rule, _ adapter.Outbound) net.Conn {
	s.md <- md
	return c
}

func pinnedRouter(t *testing.T, rules string) (adapter.Router, seen) {
	t.Helper()
	c := New()
	ctx, cancel := context.WithCancel(c.baseContext())
	t.Cleanup(cancel)
	opts, err := parse(ctx, []byte(`{"outbounds":[{"type":"direct","tag":"DIRECT"},{"type":"block","tag":"APP"}],"route":{"find_process":true,"final":"DIRECT","rules":[`+rules+`]}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := box.New(box.Options{Context: ctx, Options: opts})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	s := seen{md: make(chan adapter.InboundContext, 1)}
	b.Router().AppendTracker(s)
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	return b.Router(), s
}

// Pinned sing-box: a connection that comes with its ProcessInfo set is not
// looked up again, and rules use what was set.
func TestPinnedRouterKeepsProcessInfo(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if p, err := filepath.EvalSymlinks(self); err == nil {
		self = p
	}
	router, s := pinnedRouter(t, `{"process_path":["/set/by/linker"],"action":"route","outbound":"APP"}`)
	route := func(info *adapter.ConnectionOwner) adapter.InboundContext {
		t.Helper()
		// A real connection of this test, so sing-box can find its app.
		own, err := net.Dial("tcp4", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer own.Close()
		a, b := net.Pipe()
		defer a.Close()
		router.RouteConnectionEx(context.Background(), b, adapter.InboundContext{
			Source: M.SocksaddrFromNet(own.LocalAddr()), Destination: M.SocksaddrFromNet(ln.Addr()), ProcessInfo: info,
		}, func(error) {})
		select {
		case md := <-s.md:
			return md
		case <-time.After(5 * time.Second):
			t.Fatal("not routed")
			return adapter.InboundContext{}
		}
	}
	set := &adapter.ConnectionOwner{ProcessPath: "/set/by/linker", UserId: -1}
	if md := route(set); md.ProcessInfo != set || md.RouteOutbound != "APP" {
		t.Errorf("set: %+v by %s; sing-box looked again or ignored it", md.ProcessInfo, md.RouteOutbound)
	}
	if md := route(noApp); md.ProcessInfo != noApp || md.RouteOutbound != "DIRECT" {
		t.Errorf("no app: %+v by %s; sing-box looked again", md.ProcessInfo, md.RouteOutbound)
	}
	// The other way round: left nil, it does look.
	if md := route(nil); md.ProcessInfo == nil || filepath.Base(md.ProcessInfo.ProcessPath) != filepath.Base(self) {
		t.Errorf("nil: %+v, want this test (%s)", md.ProcessInfo, self)
	}
}

// recordingRouter stands for the box's router.
type recordingRouter struct {
	adapter.Router
	need bool
	md   adapter.InboundContext
}

func (r *recordingRouter) NeedFindProcess() bool { return r.need }
func (r *recordingRouter) PreMatch(md adapter.InboundContext, _ []byte) adapter.PreMatchResult {
	r.md = md
	return adapter.PreMatchResult{}
}
func (r *recordingRouter) RouteConnectionEx(_ context.Context, _ net.Conn, md adapter.InboundContext, _ N.CloseHandlerFunc) {
	r.md = md
}

func TestAppRouter(t *testing.T) {
	f := &fakeTable{}
	k := connKey(1000)
	f.set(rowFor(k, 7))
	l := fakeLookup(f)
	inner := &recordingRouter{need: true}
	r := &appRouter{Router: inner, apps: l}
	md := func(network, src, dst string) adapter.InboundContext {
		return adapter.InboundContext{InboundType: C.TypeTun, Network: network, Source: M.ParseSocksaddr(src), Destination: M.ParseSocksaddr(dst)}
	}
	tcp := md("tcp", "172.19.0.1:1000", "203.0.113.9:443")
	r.PreMatch(tcp, nil)
	if p := inner.md.ProcessInfo; p == nil || p.ProcessPath != `C:\app7.exe` {
		t.Errorf("rules that refuse a connection as it opens see %+v", p)
	}
	f.set()          // the app has closed it by the time it is routed
	tcp.Network = "" // as the TUN inbound routes it
	r.RouteConnectionEx(context.Background(), nil, tcp, nil)
	if p := inner.md.ProcessInfo; p == nil || p.ProcessPath != `C:\app7.exe` {
		t.Errorf("routed with %+v", p)
	}
	if f.count() != 1 {
		t.Errorf("%d reads for one connection", f.count())
	}
	for name, m := range map[string]adapter.InboundContext{
		"UDP":            md("udp", "172.19.0.1:1000", "203.0.113.9:443"),
		"IPv6":           md("tcp", "[fdfe:dcba:9876::1]:1000", "[2001:db8::1]:443"),
		"another device": md("tcp", "192.168.1.20:1000", "203.0.113.9:443"),
	} {
		if r.PreMatch(m, nil); inner.md.ProcessInfo != nil {
			t.Errorf("%s: not left to sing-box", name)
		}
	}
	inner.need = false
	if r.PreMatch(md("tcp", "172.19.0.1:1000", "203.0.113.9:443"), nil); inner.md.ProcessInfo != nil {
		t.Error("looked up although nothing needs the app")
	}
}

func TestAppCounter(t *testing.T) {
	l := newAppLookupWith((&fakeTable{}).read, fakePath)
	l.own = []netip.Addr{netip.MustParseAddr("172.19.0.1")}
	md := adapter.InboundContext{InboundType: C.TypeTun, Source: M.ParseSocksaddr("172.19.0.1:1000")}
	count := func(p *adapter.ConnectionOwner) {
		md.ProcessInfo = p
		appCounter{l}.RoutedConnection(context.Background(), nil, md, nil, nil)
	}
	count(&adapter.ConnectionOwner{ProcessID: 7, ProcessPath: `C:\a.exe`})
	count(noApp)
	count(nil)
	count(&adapter.ConnectionOwner{ProcessPath: idleProcess})
	md.Source = M.ParseSocksaddr("192.168.1.20:1000")
	count(nil)
	if c, u := l.routed.Load(), l.unknown.Load(); c != 4 || u != 3 {
		t.Errorf("%d connections, %d unknown; want 4 and 3", c, u)
	}
}

// The TUN inbound gets the router that looks apps up.
func TestTUNInboundUsesAppLookup(t *testing.T) {
	l := newAppLookupWith((&fakeTable{}).read, fakePath)
	ctx, cancel := context.WithCancel(service.ContextWith[*appLookup](boxContext(context.Background(), nil), l))
	defer cancel()
	opts, err := parse(ctx, []byte(`{"inbounds":[{"type":"tun","tag":"tun-in","address":["172.19.0.1/30","fdfe:dcba:9876::1/126"],"auto_route":true,"stack":"mixed"}],"outbounds":[{"type":"direct","tag":"DIRECT"}],"route":{"auto_detect_interface":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := box.New(box.Options{Context: ctx, Options: opts})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if len(l.own) != 2 || l.own[0] != netip.MustParseAddr("172.19.0.1") {
		t.Fatalf("the TUN inbound was built without the lookup: %v", l.own)
	}
}
