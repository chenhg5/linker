package singbox

import (
	"context"
	"net"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tun"
	singtun "github.com/sagernet/sing-tun"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// appLookup finds the app behind enhanced mode's IPv4 TCP connections on
// Windows, with one read of the system's TCP table for each or, under load,
// for all that wait at a moment.
//
// sing-box looks a connection up twice: on the TUN's packet loop as its SYN
// comes in, and again when it is routed. Each time it reads the table twice
// over (its size, then its rows). Where a read takes 10 ms or more, a tool
// that opens a few dozen connections a second kept two cores busy and held
// up every other packet (#627).
//
// Here, while reads are rare, the app is looked up at the SYN, as before,
// with one system call, and routing uses that answer. Under load the SYN
// only queues the lookup, the packet loop goes on, and routing waits for the
// answer; reads are then spaced (readBudget) and each answers more
// connections. Where a rule could need the app at the SYN nothing is queued
// (arm). (The gVisor stack, not the default, checks each SYN twice: up to two
// reads.)
//
// A connection is only answered from a read that began after it was queued,
// and both addresses must match, so a port whose connection has closed
// cannot name its former app. What the read does not find is left to
// sing-box, as before.
//
// An app that closes as soon as it has connected may be gone before a
// queued lookup. Until the connection is routed Linker's end stays open,
// which keeps the app's in FIN_WAIT_2, where Windows still names its process
// (applookup_windows_test.go).
//
// appRouter, the router given to the TUN inbound, brings it in. UDP, IPv6
// and other devices' connections keep sing-box's own lookup.
type appLookup struct {
	path func(pid uint32) string
	now  func() time.Time
	own  []netip.Addr // the TUN interface's addresses, this computer's apps' source

	armed atomic.Bool // lookups may be queued; stays set after Close

	// reading guards read, which keeps its buffer, and budget.
	reading sync.Mutex
	read    tcpTableReader
	budget  readBudget

	mu      sync.Mutex
	entries map[appKey]*appEntry
	queue   []*appEntry
	wake    chan struct{}
	stop    chan struct{}
	closing sync.Once
	done    chan struct{}

	// Counts for the samples (core.PerfSample). unknown counts by what
	// routing had, whoever looked.
	reads, routed, unknown atomic.Int64
}

// tcpRow is a connection in the system's IPv4 TCP table.
type tcpRow struct {
	local, remote netip.AddrPort
	pid           uint32 // 0: closed, no process holds it
}

// tcpTableReader calls each with every connection in the table.
type tcpTableReader func(each func(tcpRow)) error

type appKey struct{ src, dst netip.AddrPort }

type appEntry struct {
	key    appKey
	queued time.Time
	done   chan struct{} // closed once owner is set
	// owner is nil when the table did not have the connection or could not
	// be read: sing-box then looks by itself.
	owner *adapter.ConnectionOwner
}

const (
	// appEntryTTL is how long an answer waits for its connection to be
	// routed: a refused or abandoned handshake never is.
	appEntryTTL = 10 * time.Second
	// appEntriesMax bounds the connections waiting; beyond it, one is
	// looked up when it is routed.
	appEntriesMax = 4096
)

// noApp is the owner of a connection whose process may not be opened, and of
// one whose lookup is queued. Not nil: the router would look by itself.
var noApp = &adapter.ConnectionOwner{UserId: -1}

// idleProcess is sing-box's name for the owner of a closed connection.
const idleProcess = ":System Idle Process"

// appLookupOff leaves every lookup to sing-box, to compare the two:
// LINKER_SHARED_APP_LOOKUP=off.
func appLookupOff() bool { return os.Getenv("LINKER_SHARED_APP_LOOKUP") == "off" }

// newAppLookup returns a lookup that queues nothing until arm, or nil where
// the system's table is not read this way.
func newAppLookup() *appLookup {
	read, path := newTCPTable()
	if read == nil || appLookupOff() {
		return nil
	}
	return newAppLookupWith(read, path)
}

func newAppLookupWith(read tcpTableReader, path func(uint32) string) *appLookup {
	return &appLookup{
		read: read, path: path, now: time.Now,
		entries: map[appKey]*appEntry{},
		wake:    make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
}

// arm lets lookups be queued for a box about to run with opts, unless a rule
// could need the app before the connection is accepted.
func (l *appLookup) arm(opts option.Options) {
	if l == nil || !sniffBeforeApps(opts) {
		return
	}
	l.armed.Store(true)
	go l.run()
}

// Close ends the queue; connections still waiting fall back to sing-box's
// lookup.
func (l *appLookup) Close() {
	if l == nil || !l.armed.Load() {
		return
	}
	l.closing.Do(func() {
		close(l.stop)
		<-l.done
	})
}

// sniffBeforeApps reports whether, for IPv4 TCP, sing-box's check of a new
// connection (Router.PreMatch) ends before any rule that needs its app: a
// rule that sniffs everything ends it, and no rule before that one names an
// app or a rule set (which could).
func sniffBeforeApps(opts option.Options) bool {
	if opts.Route == nil {
		return false
	}
	for _, r := range opts.Route.Rules {
		if r.Type != C.RuleTypeLogical && r.DefaultOptions.Action == C.RuleActionTypeSniff &&
			reflect.DeepEqual(r.DefaultOptions.RawDefaultRule, option.RawDefaultRule{}) {
			return true
		}
		if ruleNeedsApp(r) && !ipv6Only(r) {
			return false
		}
	}
	return false
}

func ruleNeedsApp(r option.Rule) bool {
	if r.Type == C.RuleTypeLogical {
		return slices.ContainsFunc(r.LogicalOptions.Rules, ruleNeedsApp)
	}
	d := r.DefaultOptions.RawDefaultRule
	return len(d.ProcessName)+len(d.ProcessPath)+len(d.ProcessPathRegex)+len(d.PackageName)+
		len(d.PackageNameRegex)+len(d.User)+len(d.UserID)+len(d.RuleSet) > 0
}

// ipv6Only reports whether r cannot match IPv4 (compile's refusal of
// public IPv6 names Linker's own app).
func ipv6Only(r option.Rule) bool {
	if r.Type != C.RuleTypeLogical {
		return r.DefaultOptions.IPVersion == 6 && !r.DefaultOptions.Invert
	}
	return r.LogicalOptions.Mode == C.LogicalTypeAnd && !r.LogicalOptions.Invert &&
		slices.ContainsFunc(r.LogicalOptions.Rules, ipv6Only)
}

// key is what the table knows a TCP connection by; false when it is not an
// IPv4 one of this computer's apps through the TUN.
func (l *appLookup) key(md *adapter.InboundContext) (appKey, bool) {
	dst := md.Destination
	if md.OriginDestination.IsValid() {
		dst = md.OriginDestination // a Fake IP, or a name sniffed since
	}
	src := md.Source.Unwrap()
	dst = dst.Unwrap()
	if md.InboundType != C.TypeTun || !src.IsIPv4() || !dst.IsIPv4() || !slices.Contains(l.own, src.Addr) {
		return appKey{}, false
	}
	return appKey{src.AddrPort(), dst.AddrPort()}, true
}

// opened looks up a new connection, on the packet loop, and keeps the answer
// for when it is routed: at once while reads are rare and none is running,
// else by the worker. It returns what the rules checked now may see; nil when
// sing-box should look by itself.
func (l *appLookup) opened(k appKey) *adapter.ConnectionOwner {
	queues := l.armed.Load()
	l.mu.Lock()
	e := l.expectLocked(k, false)
	l.mu.Unlock()
	if queues {
		if !l.tryNow() {
			l.wakeWorker()
		}
		return noApp // no rule asks before the sniff rule ends the check (arm)
	}
	if e == nil {
		return nil
	}
	l.lookNow()
	<-e.done
	return e.owner
}

// lookNow answers what is queued, after any read that runs now.
func (l *appLookup) lookNow() {
	l.reading.Lock()
	defer l.reading.Unlock()
	l.answerQueued()
}

func (l *appLookup) wakeWorker() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *appLookup) expectLocked(k appKey, always bool) *appEntry {
	if e := l.entries[k]; e != nil {
		select {
		case <-e.done: // an earlier connection's, never routed
		default:
			return e // the same SYN again
		}
	}
	if len(l.entries) >= appEntriesMax && !always {
		return nil
	}
	e := &appEntry{key: k, queued: l.now(), done: make(chan struct{})}
	l.entries[k] = e
	l.queue = append(l.queue, e)
	return e
}

// owner is the app of a connection being routed, waiting for it to be
// looked up; nil when sing-box should look by itself.
func (l *appLookup) owner(ctx context.Context, k appKey) *adapter.ConnectionOwner {
	l.mu.Lock()
	e := l.entries[k]
	late := e == nil || l.now().Sub(e.queued) > appEntryTTL
	if late {
		delete(l.entries, k)
		e = l.expectLocked(k, true)
	}
	delete(l.entries, k)
	l.mu.Unlock()
	if late {
		if l.armed.Load() {
			l.wakeWorker()
		} else {
			l.lookNow()
		}
	}
	select {
	case <-e.done:
	case <-l.stop:
		return nil
	case <-ctx.Done():
		return nil
	}
	return e.owner
}

// tryNow answers what is queued on the caller's goroutine, if it may.
func (l *appLookup) tryNow() bool {
	if !l.reading.TryLock() {
		return false
	}
	defer l.reading.Unlock()
	if !l.budget.rare(l.now()) {
		return false
	}
	l.answerQueued()
	return true
}

// spacing is how long the worker puts its next read off.
func (l *appLookup) spacing() time.Duration {
	l.reading.Lock()
	defer l.reading.Unlock()
	return l.budget.wait(l.now())
}

func (l *appLookup) run() {
	defer close(l.done)
	for {
		select {
		case <-l.stop:
			return
		case <-l.wake:
		}
		if wait := l.spacing(); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-l.stop:
				t.Stop()
				return
			case <-t.C:
			}
		}
		l.lookNow()
	}
}

// answerQueued looks up everything queued by now. l.reading is held.
func (l *appLookup) answerQueued() {
	l.mu.Lock()
	batch, now := l.queue, l.now()
	l.queue = nil
	for k, e := range l.entries {
		if now.Sub(e.queued) > appEntryTTL {
			delete(l.entries, k)
		}
	}
	l.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	start := l.now()
	l.answer(batch)
	l.budget.spent(start, l.now())
}

// answer finds the apps of batch in one read of the table.
func (l *appLookup) answer(batch []*appEntry) {
	want := make(map[appKey]*appEntry, len(batch))
	for _, e := range batch {
		want[e.key] = e
	}
	pids := make(map[appKey]uint32, len(batch))
	l.reads.Add(1)
	// Both addresses must match: a port whose connection closed may
	// already be another app's.
	err := l.read(func(r tcpRow) {
		if k := (appKey{r.local, r.remote}); r.pid != 0 && want[k] != nil {
			pids[k] = r.pid
		}
	})
	paths := map[uint32]string{}
	for _, e := range batch {
		if pid, ok := pids[e.key]; ok && err == nil {
			e.owner = noApp
			p, seen := paths[pid]
			if !seen {
				p = l.path(pid)
				paths[pid] = p
			}
			if p != "" {
				e.owner = &adapter.ConnectionOwner{ProcessID: pid, ProcessPath: p, UserId: -1}
			}
		}
		close(e.done)
	}
}

// readBudget spaces the reads of the table once they take more than
// readShare of the time. Up to readBurst of reading is free, so a page that
// opens a handful of connections waits for no one.
type readBudget struct {
	debt time.Duration // reading beyond what the time that passed pays for
	at   time.Time
}

const (
	readShare   = 5 // one part in five
	readBurst   = 40 * time.Millisecond
	readMaxWait = 50 * time.Millisecond
	readRare    = 10 * time.Millisecond // less than this unpaid: reads are rare
)

func (b *readBudget) pay(now time.Time) {
	if !b.at.IsZero() {
		b.debt = max(0, b.debt-now.Sub(b.at)/readShare)
	}
	b.at = now
}

// rare reports whether the packet loop may read by itself.
func (b *readBudget) rare(now time.Time) bool {
	b.pay(now)
	return b.debt < readRare
}

// wait is how long to put the next read off.
func (b *readBudget) wait(now time.Time) time.Duration {
	b.pay(now)
	return min(max(0, b.debt-readBurst)*readShare, readMaxWait)
}

// spent notes a read. The debt stays within what readMaxWait pays back.
func (b *readBudget) spent(start, end time.Time) {
	b.pay(end)
	b.debt = min(b.debt+end.Sub(start), readBurst+readMaxWait/readShare)
}

// newTUN is the TUN inbound with Linker's app lookup, where the box's
// context holds one (baseContext).
func newTUN(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TunInboundOptions) (adapter.Inbound, error) {
	if l := service.FromContext[*appLookup](ctx); l != nil {
		for _, p := range options.Address {
			l.own = append(l.own, p.Addr())
		}
		router = &appRouter{Router: router, apps: l}
	}
	return tun.NewInbound(ctx, router, logger, tag, options)
}

// appRouter is the box's router with the apps of the TUN's IPv4 TCP
// connections filled in by appLookup.
//
// It relies on three things in the pinned sing-box, each with a test
// (applookup_test.go): tun.NewInbound takes the router it calls, a set
// ProcessInfo is not looked up again, and for TCP a sniff rule ends PreMatch.
type appRouter struct {
	adapter.Router
	apps *appLookup
}

func (r *appRouter) key(md *adapter.InboundContext) (appKey, bool) {
	if md.ProcessInfo != nil || !r.NeedFindProcess() {
		return appKey{}, false
	}
	return r.apps.key(md)
}

// PreMatch runs on the TUN's packet loop, for each SYN.
func (r *appRouter) PreMatch(md adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	if md.Network == N.NetworkTCP {
		if k, ok := r.key(&md); ok {
			md.ProcessInfo = r.apps.opened(k)
		}
	}
	return r.Router.PreMatch(md, firstPacket)
}

func (r *appRouter) RouteConnectionEx(ctx context.Context, conn net.Conn, md adapter.InboundContext, onClose N.CloseHandlerFunc) {
	if k, ok := r.key(&md); ok {
		md.ProcessInfo = r.apps.owner(ctx, k)
	}
	r.Router.RouteConnectionEx(ctx, conn, md, onClose)
}

// appCounter is a tracker that counts, for the samples, the connections
// appLookup is for as they are routed, and those routed without an app.
type appCounter struct{ apps *appLookup }

func (t appCounter) RoutedConnection(_ context.Context, conn net.Conn, md adapter.InboundContext, _ adapter.Rule, _ adapter.Outbound) net.Conn {
	if md.InboundType == C.TypeTun && md.Source.IsIPv4() && slices.Contains(t.apps.own, md.Source.Addr) {
		t.apps.routed.Add(1)
		if p := md.ProcessInfo; p == nil || p.ProcessPath == "" || p.ProcessPath == idleProcess {
			t.apps.unknown.Add(1)
		}
	}
	return conn
}

func (t appCounter) RoutedPacketConnection(_ context.Context, conn N.PacketConn, _ adapter.InboundContext, _ adapter.Rule, _ adapter.Outbound) N.PacketConn {
	return conn
}

func (t appCounter) RoutedFlow(context.Context, adapter.InboundContext, adapter.Rule, adapter.Outbound) singtun.FlowTracker {
	return nil
}
