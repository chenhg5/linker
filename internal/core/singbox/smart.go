package singbox

import (
	"context"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/group"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/core"
)

// smartOptions configure a linker-smart outbound: connections go to the
// member that scores best on recent real connections and health checks
// (see smartscore.go).
type smartOptions struct {
	Outbounds []string           `json:"outbounds"`
	URL       string             `json:"url,omitempty"`
	Interval  badoption.Duration `json:"interval,omitempty"`
	Timeout   badoption.Duration `json:"timeout,omitempty"`
}

// smart is a plain outbound (not an adapter.OutboundGroup), like fallback,
// so that it sees every connection: whether it opened and how long that
// took. Core.Groups lists it as a group all the same.
type smart struct {
	outbound.Adapter
	ctx      context.Context
	manager  adapter.OutboundManager
	logger   log.ContextLogger
	tags     []string
	link     string
	interval time.Duration
	timeout  time.Duration
	history  *urltest.HistoryStorage
	now      func() time.Time

	members []adapter.Outbound

	mu       sync.Mutex
	hist     []smartHistory
	cur      int
	switched time.Time // when cur last changed
	last     *core.GroupSwitch
	lastUsed time.Time
	checking bool
	wake     chan struct{}
}

func newSmart(ctx context.Context, _ adapter.Router, logger log.ContextLogger, tag string, opt smartOptions) (adapter.Outbound, error) {
	if len(opt.Outbounds) == 0 {
		return nil, E.New("missing tags")
	}
	for i, t := range opt.Outbounds {
		if slices.Contains(opt.Outbounds[:i], t) {
			return nil, E.New("duplicate tag: ", t)
		}
	}
	s := &smart{
		Adapter:  outbound.NewAdapter(compile.TypeSmart, tag, []string{N.NetworkTCP, N.NetworkUDP}, opt.Outbounds),
		ctx:      ctx,
		manager:  service.FromContext[adapter.OutboundManager](ctx),
		logger:   logger,
		tags:     opt.Outbounds,
		link:     opt.URL,
		interval: time.Duration(opt.Interval),
		timeout:  time.Duration(opt.Timeout),
		now:      time.Now,
		hist:     make([]smartHistory, len(opt.Outbounds)),
		wake:     make(chan struct{}, 1),
	}
	if s.interval <= 0 {
		s.interval = fallbackDefaultInterval
	}
	if s.timeout <= 0 {
		s.timeout = fallbackDefaultTimeout
	}
	return s, nil
}

func (s *smart) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateStart:
		for i, t := range s.tags {
			ob, ok := s.manager.Outbound(t)
			if !ok {
				return E.New("outbound ", i, " not found: ", t)
			}
			s.members = append(s.members, ob)
		}
		s.history = service.PtrFromContext[urltest.HistoryStorage](s.ctx)
	case adapter.StartStateStarted:
		ctx, cancel := context.WithCancel(s.ctx)
		s.mu.Lock()
		s.lastUsed = s.now() // test once at start
		s.mu.Unlock()
		go s.loop(ctx)
		scope.Add(func() error { cancel(); return nil })
	}
	return nil
}

func (s *smart) idle() time.Duration { return max(fallbackIdle, s.interval) }

// loop runs health checks every interval while the group is in use, and
// at once when woken (the group was used after being idle).
func (s *smart) loop(ctx context.Context) {
	tick := time.NewTicker(s.interval)
	defer tick.Stop()
	s.check(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			active := s.now().Sub(s.lastUsed) < s.idle()
			s.mu.Unlock()
			if active {
				s.check(ctx)
			}
		case <-s.wake:
			s.check(ctx)
		}
	}
}

func (s *smart) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// check tests every member concurrently, records the results and then
// decides, so a round is judged as a whole.
func (s *smart) check(ctx context.Context) {
	s.mu.Lock()
	if s.checking {
		s.mu.Unlock()
		return
	}
	s.checking = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.checking = false
		s.mu.Unlock()
	}()
	type result struct {
		ms  uint16
		err error
	}
	results := make([]result, len(s.members))
	var wg sync.WaitGroup
	for i, ob := range s.members {
		wg.Add(1)
		go func(i int, ob adapter.Outbound) {
			defer wg.Done()
			tctx, cancel := context.WithTimeout(ctx, s.timeout)
			defer cancel()
			ms, err := urltest.URLTest(tctx, s.link, ob)
			results[i] = result{ms, err}
		}(i, ob)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for i, r := range results {
		tag := group.RealTag(s.members[i], "")
		if r.err != nil {
			s.hist[i].add(smartResult{at: now, test: true})
			if s.history != nil {
				s.history.DeleteURLTestHistory(tag)
			}
			continue
		}
		s.hist[i].add(smartResult{at: now, ok: true, ms: int(r.ms), test: true})
		if s.history != nil {
			s.history.StoreURLTestHistory(tag, &adapter.URLTestHistory{Time: now, Delay: r.ms})
		}
	}
	s.decideLocked(now)
}

// scoresLocked scores every member now.
func (s *smart) scoresLocked(now time.Time) []smartScore {
	out := make([]smartScore, len(s.hist))
	for i := range s.hist {
		out[i] = s.hist[i].score(now)
	}
	return out
}

// decideLocked moves to another member when smartDecide says so.
func (s *smart) decideLocked(now time.Time) {
	scores := s.scoresLocked(now)
	cur := s.cur
	next, move := smartDecide(cur, scores, now, s.switched)
	if next == cur || next < 0 {
		return
	}
	s.cur, s.switched = next, now
	if move == smartStay {
		return
	}
	from, to := s.tags[cur], s.tags[next]
	s.last = &core.GroupSwitch{From: from, To: to, Reason: smartReason(move, from, to, scores[cur], scores[next]), Failover: move == smartFailover, At: now}
	s.logger.Info("switched to ", to, ": ", s.last.Reason)
}

// pickLocked is the member for a connection on network: the current one,
// or the first that carries the network when it does not.
func (s *smart) pickLocked(network string) int {
	if slices.Contains(s.members[s.cur].Network(), network) {
		return s.cur
	}
	for i, ob := range s.members {
		if slices.Contains(ob.Network(), network) {
			return i
		}
	}
	return -1
}

func (s *smart) use(network string) (int, adapter.Outbound) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Sub(s.lastUsed) >= s.idle() {
		s.poke()
	}
	s.lastUsed = now
	i := s.pickLocked(network)
	if i < 0 {
		return -1, nil
	}
	return i, s.members[i]
}

// result records a real connection through member i that took took.
// Connections the app closed or canceled say nothing about the member. A
// UDP "connection" opens without talking to the server, so only its
// failures count.
func (s *smart) result(ctx context.Context, i int, network string, took time.Duration, err error) {
	if err != nil && E.IsClosedOrCanceled(err) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	h := &s.hist[i]
	switch {
	case err != nil:
		s.logger.ErrorContext(ctx, err)
		h.add(smartResult{at: now})
	case network == N.NetworkUDP:
		h.failures = 0
		return
	default:
		h.add(smartResult{at: now, ok: true, ms: int(took.Milliseconds())})
	}
	s.decideLocked(now)
}

// All lists the members.
func (s *smart) All() []string { return s.tags }

// Selected is the member connections on network go to now.
func (s *smart) Selected(network string) adapter.Outbound {
	if network == "" {
		network = N.NetworkTCP
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.pickLocked(network); i >= 0 {
		return s.members[i]
	}
	return nil
}

// Scores reports every member's score and the latest switch.
func (s *smart) Scores() (map[string]core.MemberScore, *core.GroupSwitch) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]core.MemberScore{}
	for i, sc := range s.scoresLocked(s.now()) {
		out[s.tags[i]] = core.MemberScore{
			Score:       int(sc.Score + 0.5),
			SuccessRate: float64(int(sc.Success*100+0.5)) / 100,
			LatencyMS:   int(sc.Latency + 0.5),
			Samples:     sc.Samples,
			Down:        sc.Down,
		}
		if !sc.Known {
			m := out[s.tags[i]]
			m.SuccessRate, m.LatencyMS = 0, 0
			out[s.tags[i]] = m
		}
	}
	var last *core.GroupSwitch
	if s.last != nil {
		l := *s.last
		last = &l
	}
	return out, last
}

// URLTest tests every member now.
func (s *smart) URLTest(ctx context.Context) (map[string]uint16, error) {
	s.check(ctx)
	out := map[string]uint16{}
	for _, ob := range s.members {
		if s.history != nil {
			if h := s.history.LoadURLTestHistory(group.RealTag(ob, "")); h != nil {
				out[ob.Tag()] = h.Delay
			}
		}
	}
	return out, nil
}

// DialContext implements adapter.Outbound.
func (s *smart) DialContext(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	nw := N.NetworkName(network)
	i, ob := s.use(nw)
	if ob == nil {
		return nil, E.New("missing supported outbound")
	}
	start := time.Now()
	conn, err := ob.DialContext(ctx, network, dest)
	s.result(ctx, i, nw, time.Since(start), err)
	return conn, err
}

// ListenPacket implements adapter.Outbound.
func (s *smart) ListenPacket(ctx context.Context, dest M.Socksaddr) (net.PacketConn, error) {
	i, ob := s.use(N.NetworkUDP)
	if ob == nil {
		return nil, E.New("missing supported outbound")
	}
	conn, err := ob.ListenPacket(ctx, dest)
	s.result(ctx, i, N.NetworkUDP, 0, err)
	return conn, err
}
