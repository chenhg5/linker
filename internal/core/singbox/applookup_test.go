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

// fakeTable is a TCP table for tests: each read takes delay.
type fakeTable struct {
	mu    sync.Mutex
	rows  []tcpRow
	delay time.Duration
	err   error
	reads int
	ended time.Time
	gate  chan struct{} // when set, a read waits here after it has copied the rows
	began chan struct{}
}

func (f *fakeTable) read(each func(tcpRow)) error {
	f.mu.Lock()
	rows, delay, err, gate, began := append([]tcpRow(nil), f.rows...), f.delay, f.err, f.gate, f.began
	f.reads++
	f.mu.Unlock()
	if began != nil {
		began <- struct{}{}
	}
	if gate != nil {
		<-gate
	}
	time.Sleep(delay)
	for _, r := range rows {
		each(r)
	}
	f.mu.Lock()
	f.ended = time.Now()
	f.mu.Unlock()
	return err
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

// queue leaves the lookup of k to the worker, as under load.
func queue(l *appLookup, k appKey) *appEntry {
	l.mu.Lock()
	e := l.expectLocked(k, false)
	l.mu.Unlock()
	l.wakeWorker()
	return e
}

func rowFor(k appKey, pid uint32) tcpRow { return tcpRow{local: k.src, remote: k.dst, pid: pid} }

// fakeLookup never queues, as where a rule could need the app at the SYN.
func fakeLookup(f *fakeTable) *appLookup {
	l := newAppLookupWith(f.read, fakePath)
	l.own = []netip.Addr{netip.MustParseAddr("172.19.0.1")}
	return l
}

func runningLookup(t *testing.T, f *fakeTable) *appLookup {
	t.Helper()
	l := fakeLookup(f)
	l.arm(enhancedOptions(t, `{"action":"sniff"}`))
	if !l.armed.Load() {
		t.Fatal("not armed")
	}
	t.Cleanup(l.Close)
	return l
}

func enhancedOptions(t *testing.T, rules string) option.Options {
	t.Helper()
	opts, err := parse(boxContext(context.Background(), nil), []byte(`{"outbounds":[{"type":"direct","tag":"DIRECT"}],"route":{"find_process":true,"rules":[`+rules+`]}}`))
	if err != nil {
		t.Fatal(err)
	}
	return opts
}

func TestAppLookupAnswers(t *testing.T) {
	for _, queues := range []bool{true, false} {
		f := &fakeTable{}
		l := fakeLookup(f)
		if queues {
			l = runningLookup(t, f)
		}
		a, closed, hidden, reused := connKey(1000), connKey(1001), connKey(1002), connKey(1003)
		other := reused
		other.dst = netip.MustParseAddrPort("198.51.100.1:80")
		f.set(rowFor(a, 0), rowFor(a, 7), rowFor(closed, 0), rowFor(hidden, 99), rowFor(other, 8))
		for _, c := range []struct {
			name  string
			key   appKey
			found bool // else it is left to sing-box
			want  string
		}{
			{"an app", a, true, `C:\app7.exe`},
			{"already closed", closed, false, ""},
			{"a process that may not be opened", hidden, true, ""},
			{"its port is another app's by now", reused, false, ""},
			{"not in the table", connKey(1004), false, ""},
		} {
			before := f.count()
			atSYN, o := l.opened(c.key), l.owner(context.Background(), c.key)
			if (o != nil) != c.found || o != nil && (o.ProcessPath != c.want || o.UserId != -1) {
				t.Errorf("%s (queues %v): got %+v, want path %q, found %v", c.name, queues, o, c.want, c.found)
			}
			if want := map[bool]*adapter.ConnectionOwner{true: noApp, false: o}[queues]; atSYN != want {
				t.Errorf("%s (queues %v): rules at the SYN see %+v, want %+v", c.name, queues, atSYN, want)
			}
			if n := f.count() - before; n != 1 {
				t.Errorf("%s (queues %v): %d reads", c.name, queues, n)
			}
		}
		// A connection sing-box routes without the check first.
		if o := l.owner(context.Background(), a); o == nil || o.ProcessID != 7 {
			t.Errorf("queues %v, not opened first: %+v", queues, o)
		}
		f.mu.Lock()
		f.err = errors.New("no table")
		f.mu.Unlock()
		l.opened(a)
		for range 2 {
			if o := l.owner(context.Background(), a); o != nil {
				t.Errorf("queues %v: a failed read must leave the lookup to sing-box, got %+v", queues, o)
			}
		}
		l.mu.Lock()
		if len(l.entries) != 0 {
			t.Errorf("queues %v: %d answers left behind", queues, len(l.entries))
		}
		l.mu.Unlock()
	}
}

// A connection queued while a read runs is not answered from it: the
// port's row there may be its former app's.
func TestAppLookupNeverUsesAnOlderRead(t *testing.T) {
	f := &fakeTable{gate: make(chan struct{}), began: make(chan struct{}, 8)}
	l := runningLookup(t, f)
	k := connKey(1000)
	f.set(rowFor(k, 7))
	queue(l, connKey(1))
	<-f.began // has read app 7's row
	f.set(rowFor(k, 8))
	queue(l, k)
	close(f.gate)
	if o := l.owner(context.Background(), k); o == nil || o.ProcessID != 8 {
		t.Fatalf("got %+v, want app 8", o)
	}
}

// An answer nobody came for is not given to a later connection with the
// same addresses.
func TestAppLookupReusedAddresses(t *testing.T) {
	f := &fakeTable{}
	l := runningLookup(t, f)
	k := connKey(1000)
	f.set(rowFor(k, 7))
	<-queue(l, k).done // the app gave up
	f.set(rowFor(k, 8))
	l.opened(k)
	if o := l.owner(context.Background(), k); o == nil || o.ProcessID != 8 {
		t.Fatalf("got %+v, want app 8", o)
	}
}

// Nor does it stay, or answer once it is old.
func TestAppLookupOldAnswers(t *testing.T) {
	f := &fakeTable{}
	l := fakeLookup(f)
	now := time.Now()
	l.now = func() time.Time { return now }
	k := connKey(1000)
	f.set(rowFor(k, 7))
	l.opened(k)
	f.set(rowFor(k, 8))
	if o := l.opened(k); o == nil || o.ProcessID != 8 {
		t.Errorf("a new SYN: got %+v, want app 8", o)
	}
	f.set(rowFor(k, 9))
	now = now.Add(appEntryTTL + time.Second)
	if o := l.owner(context.Background(), k); o == nil || o.ProcessID != 9 {
		t.Errorf("after the answer went stale: got %+v, want app 9", o)
	}
	l.opened(k)
	now = now.Add(appEntryTTL + time.Second)
	l.opened(connKey(1))
	if _, kept := l.entries[k]; kept || len(l.entries) != 1 {
		t.Errorf("old answers kept: %d", len(l.entries))
	}
}

func TestAppLookupBounded(t *testing.T) {
	f := &fakeTable{}
	l := fakeLookup(f)
	for p := range appEntriesMax + 10 {
		k := connKey(uint16(p + 1))
		f.set(rowFor(k, 7))
		l.opened(k)
	}
	if len(l.entries) != appEntriesMax {
		t.Errorf("%d answers, want %d", len(l.entries), appEntriesMax)
	}
	if o := l.owner(context.Background(), connKey(appEntriesMax+10)); o == nil || o.ProcessID != 7 {
		t.Errorf("beyond the bound: %+v", o)
	}
}

func TestAppLookupSwitchedOff(t *testing.T) {
	t.Setenv("LINKER_SHARED_APP_LOOKUP", "off")
	if newAppLookup() != nil {
		t.Error("in use although it is switched off")
	}
}

// One connection at a time waits for its own read and nothing more, as
// with sing-box's lookup.
func TestAppLookupRareIsImmediate(t *testing.T) {
	var b readBudget
	now := time.Unix(1000, 0)
	for i := range 200 { // a 5 ms read every 30 ms
		if w := b.wait(now); w != 0 {
			t.Fatalf("read %d waits %v", i, w)
		}
		b.spent(now, now.Add(5*time.Millisecond))
		now = now.Add(30 * time.Millisecond)
	}
	// A page's burst after a quiet moment, on a computer with slow reads.
	b = readBudget{}
	for i := range 4 {
		if w := b.wait(now); w != 0 {
			t.Fatalf("burst read %d waits %v", i, w)
		}
		b.spent(now, now.Add(10*time.Millisecond))
		now = now.Add(10 * time.Millisecond)
	}
}

func TestAppLookupBudgetUnderLoad(t *testing.T) {
	for _, read := range []time.Duration{time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond} {
		var b readBudget
		start := time.Unix(1000, 0)
		now, busy := start, time.Duration(0)
		for now.Sub(start) < 30*time.Second {
			w := b.wait(now)
			if w > readMaxWait {
				t.Fatalf("waits %v", w)
			}
			now = now.Add(w)
			b.spent(now, now.Add(read))
			now, busy = now.Add(read), busy+read
		}
		if share := busy.Seconds() / now.Sub(start).Seconds(); share > 0.30 {
			t.Errorf("%v reads take %.0f%% of the time", read, share*100)
		}
	}
}

// Many connections at once share reads (#627).
func TestAppLookupSharesReads(t *testing.T) {
	f := &fakeTable{delay: 10 * time.Millisecond}
	l := runningLookup(t, f)
	var rows []tcpRow
	for i := range 200 {
		rows = append(rows, rowFor(connKey(uint16(1000+i)), uint32(100+i)))
	}
	f.set(rows...)
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k := connKey(uint16(1000 + i))
			l.opened(k)
			if o := l.owner(context.Background(), k); o == nil || o.ProcessID != uint32(100+i) {
				t.Errorf("connection %d: %+v", i, o)
			}
		}()
	}
	wg.Wait()
	if n := f.count(); n > 20 {
		t.Errorf("200 connections took %d reads", n)
	}
}

// While reads are rare the packet loop looks the app up itself, so an app
// that closes at once is still known; under load it never waits for a read.
func TestAppLookupOnThePacketLoop(t *testing.T) {
	f := &fakeTable{delay: 50 * time.Millisecond} // well over readRare, for slow test machines
	l := runningLookup(t, f)
	k := connKey(1000)
	f.set(rowFor(k, 7))
	l.opened(k)
	f.set() // closed already
	if o := l.owner(context.Background(), k); o == nil || o.ProcessID != 7 {
		t.Fatalf("got %+v, want app 7 from a read as the connection opened", o)
	}
	// Reads are not rare any more.
	f.mu.Lock()
	f.gate = make(chan struct{})
	f.mu.Unlock()
	passed := make(chan struct{})
	go func() {
		for i := range 50 {
			l.opened(connKey(uint16(2000 + i)))
		}
		close(passed)
	}()
	select {
	case <-passed:
	case <-time.After(5 * time.Second):
		t.Fatal("the packet loop waits for a read")
	}
	close(f.gate)
}

func TestAppLookupClose(t *testing.T) {
	f := &fakeTable{gate: make(chan struct{}), began: make(chan struct{}, 8)}
	l := runningLookup(t, f)
	queue(l, connKey(1))
	<-f.began
	got := make(chan *adapter.ConnectionOwner)
	go func() { got <- l.owner(context.Background(), connKey(2)) }()
	go l.Close()
	if o := <-got; o != nil {
		t.Errorf("got %+v after closing", o)
	}
	close(f.gate)
	l.Close()
	(*appLookup)(nil).Close()
}

func TestAppLookupOnlyWhereTheSniffRuleComesFirst(t *testing.T) {
	sniff := `{"action":"sniff"}`
	ipv6 := `{"type":"logical","mode":"and","rules":[{"ip_version":6},{"ip_is_private":true,"invert":true},{"process_path":["x"],"invert":true}],"action":"reject"}`
	for _, c := range []struct {
		name, rules string
		want        bool
	}{
		{"sniff first", sniff, true},
		{"LAN sources and IPv6 off first", `{"source_ip_cidr":["10.0.0.0/8"],"invert":true,"action":"reject"},` + ipv6 + `,` + sniff, true},
		{"no sniffing", `{"port":25,"action":"reject"}`, false},
		{"an app rule first", `{"process_name":["a.exe"],"action":"reject"},` + sniff, false},
		{"an app in a logical rule first", `{"type":"logical","mode":"or","rules":[{"ip_version":6},{"process_name":["a.exe"]}],"action":"reject"},` + sniff, false},
		{"a rule set first", `{"rule_set":["s"],"action":"reject"},` + sniff, false},
		{"sniffing one port first", `{"port":443,"action":"sniff"},{"process_name":["a.exe"],"action":"reject"},` + sniff, false},
	} {
		if got := sniffBeforeApps(enhancedOptions(t, c.rules)); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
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

// Pinned sing-box: for TCP, a sniff rule ends the check of a new connection
// before the rules after it, so no rule misses the app there.
func TestPinnedRouterSniffEndsPreMatchForTCP(t *testing.T) {
	app := `{"process_path":["/set/by/linker"],"action":"reject"}`
	md := adapter.InboundContext{
		Inbound: "tun-in", InboundType: C.TypeTun, Network: N.NetworkTCP,
		Source:      M.ParseSocksaddr("172.19.0.1:1000"),
		Destination: M.ParseSocksaddr("203.0.113.9:443"),
		ProcessInfo: &adapter.ConnectionOwner{ProcessPath: "/set/by/linker", UserId: -1},
	}
	with, _ := pinnedRouter(t, `{"action":"sniff"},`+app)
	if got := with.PreMatch(md, nil).Action; got != adapter.PreMatchContinue {
		t.Errorf("after a sniff rule: action %v, want continue", got)
	}
	without, _ := pinnedRouter(t, app)
	if got := without.PreMatch(md, nil).Action; got != adapter.PreMatchReject {
		t.Errorf("without one: action %v, want reject (the test no longer shows the difference)", got)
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
	l := runningLookup(t, f)
	inner := &recordingRouter{need: true}
	r := &appRouter{Router: inner, apps: l}
	md := func(network, src, dst string) adapter.InboundContext {
		return adapter.InboundContext{InboundType: C.TypeTun, Network: network, Source: M.ParseSocksaddr(src), Destination: M.ParseSocksaddr(dst)}
	}
	tcp := md("tcp", "172.19.0.1:1000", "203.0.113.9:443")
	r.PreMatch(tcp, nil)
	if inner.md.ProcessInfo != noApp {
		t.Error("the packet loop's check would look the app up")
	}
	// Where a rule could ask before the sniff rule, it gets the app.
	never := &appRouter{Router: inner, apps: fakeLookup(f)}
	never.PreMatch(tcp, nil)
	if p := inner.md.ProcessInfo; p == nil || p.ProcessPath != `C:\app7.exe` {
		t.Errorf("rules that refuse a connection as it opens see %+v", p)
	}
	before := f.count()
	f.set()          // the app has closed it by the time it is routed
	tcp.Network = "" // as the TUN inbound routes it
	r.RouteConnectionEx(context.Background(), nil, tcp, nil)
	if p := inner.md.ProcessInfo; p == nil || p.ProcessPath != `C:\app7.exe` {
		t.Errorf("routed with %+v", p)
	}
	if p := inner.md.ProcessInfo; f.count() != before {
		t.Errorf("read again when routed (%+v)", p)
	}
	never.RouteConnectionEx(context.Background(), nil, tcp, nil)
	if p := inner.md.ProcessInfo; p == nil || p.ProcessPath != `C:\app7.exe` || f.count() != before {
		t.Errorf("never queued: routed with %+v, %d more reads", p, f.count()-before)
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

// The TUN inbound gets the router that shares lookups.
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
