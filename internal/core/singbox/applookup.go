package singbox

import (
	"context"
	"net"
	"net/netip"
	"os"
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
// Windows with one read of the system's TCP table for each.
//
// sing-box looks a connection up twice: on the TUN's packet loop as its SYN
// comes in, and again when it is routed. Each time it reads the table twice
// over (its size, then its rows). Where a read takes 10 ms or more, a tool
// that opens a few dozen connections a second kept two cores busy (#627).
//
// Here the app is looked up at the SYN, as before, with one system call, and
// routing uses that answer. Both addresses must match, so a port whose
// connection has closed cannot name its former app. What the read does not
// find is left to sing-box, as before. (The gVisor stack, not the default,
// checks each SYN twice: two reads.)
//
// appRouter, the router given to the TUN inbound, brings it in. UDP, IPv6
// and other devices' connections keep sing-box's own lookup.
type appLookup struct {
	path func(pid uint32) string
	now  func() time.Time
	own  []netip.Addr // the TUN interface's addresses, this computer's apps' source

	// reading guards read, which keeps its buffer.
	reading sync.Mutex
	read    tcpTableReader

	mu      sync.Mutex
	answers map[appKey]appAnswer // of connections not routed yet
	swept   time.Time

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

type appAnswer struct {
	owner *adapter.ConnectionOwner
	at    time.Time
}

const (
	// appAnswerTTL is how long an answer waits for its connection to be
	// routed: a refused or abandoned handshake never is.
	appAnswerTTL = 10 * time.Second
	// appAnswersMax bounds the answers waiting; beyond it, a connection is
	// looked up again when it is routed.
	appAnswersMax = 4096
)

// noApp is the owner of a connection whose process may not be opened. Not
// nil: the router would look again, to no avail.
var noApp = &adapter.ConnectionOwner{UserId: -1}

// idleProcess is sing-box's name for the owner of a closed connection.
const idleProcess = ":System Idle Process"

// appLookupOff leaves every lookup to sing-box, to compare the two:
// LINKER_SHARED_APP_LOOKUP=off.
func appLookupOff() bool { return os.Getenv("LINKER_SHARED_APP_LOOKUP") == "off" }

// newAppLookup returns nil where the system's table is not read this way.
func newAppLookup() *appLookup {
	read, path := newTCPTable()
	if read == nil || appLookupOff() {
		return nil
	}
	return newAppLookupWith(read, path)
}

func newAppLookupWith(read tcpTableReader, path func(uint32) string) *appLookup {
	return &appLookup{read: read, path: path, now: time.Now, answers: map[appKey]appAnswer{}}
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

// find looks a connection up in one read of the table: nil when the table
// does not have it or could not be read, so that sing-box looks by itself.
func (l *appLookup) find(k appKey) *adapter.ConnectionOwner {
	var pid uint32
	l.reads.Add(1)
	l.reading.Lock()
	err := l.read(func(r tcpRow) {
		if r.pid != 0 && r.local == k.src && r.remote == k.dst {
			pid = r.pid
		}
	})
	l.reading.Unlock()
	if err != nil || pid == 0 {
		return nil
	}
	if p := l.path(pid); p != "" {
		return &adapter.ConnectionOwner{ProcessID: pid, ProcessPath: p, UserId: -1}
	}
	return noApp
}

// opened looks up a new connection, on the packet loop, and keeps the answer
// for when it is routed. nil when sing-box should look by itself.
func (l *appLookup) opened(k appKey) *adapter.ConnectionOwner {
	o := l.find(k)
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) > appAnswerTTL {
		l.swept = now
		for k, a := range l.answers {
			if now.Sub(a.at) > appAnswerTTL {
				delete(l.answers, k)
			}
		}
	}
	// An earlier connection with the same addresses, never routed, must not
	// answer for this one.
	delete(l.answers, k)
	if o != nil && len(l.answers) < appAnswersMax {
		l.answers[k] = appAnswer{o, now}
	}
	return o
}

// owner is the app of a connection being routed; nil when sing-box should
// look by itself.
func (l *appLookup) owner(k appKey) *adapter.ConnectionOwner {
	l.mu.Lock()
	a, ok := l.answers[k]
	delete(l.answers, k)
	l.mu.Unlock()
	if ok && l.now().Sub(a.at) <= appAnswerTTL {
		return a.owner
	}
	return l.find(k)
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
// It relies on two things in the pinned sing-box, each with a test
// (applookup_test.go): tun.NewInbound takes the router it calls, and a set
// ProcessInfo is not looked up again.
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
		md.ProcessInfo = r.apps.owner(k)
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
