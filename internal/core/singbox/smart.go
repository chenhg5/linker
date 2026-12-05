package singbox

import (
	"context"
	"math"
	"math/rand/v2"
	"net"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing/common/bufio"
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

	dests     *smartDests    // per-destination results (smartdest.go)
	rnd       func() float64 // [0,1), for exploration
	checkNext int            // where the next capped health check round rotates from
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
		dests:    newSmartDests(smartDestMax),
		rnd:      rand.Float64,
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
	s.check(ctx, false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			active := s.now().Sub(s.lastUsed) < s.idle()
			s.mu.Unlock()
			if active {
				s.check(ctx, false)
			}
		case <-s.wake:
			s.check(ctx, false)
		}
	}
}

func (s *smart) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// A health check round in a group of more than smartCheckBest +
// smartCheckRotate members tests every member not tested yet (all of them
// in the first round, and after a reload), the current member, the
// smartCheckBest best-scoring others and smartCheckRotate more in turn, so
// a group over hundreds of nodes does not test them all every interval.
// At most smartCheckParallel tests run at once.
const (
	smartCheckBest     = 6
	smartCheckRotate   = 6
	smartCheckParallel = 16
)

// checkSetLocked is which members a round tests (all of them when asked).
func (s *smart) checkSetLocked(now time.Time, all bool) []int {
	n := len(s.members)
	out := make([]int, 0, min(n, smartCheckBest+smartCheckRotate+1))
	if all || n <= smartCheckBest+smartCheckRotate {
		for i := range n {
			out = append(out, i)
		}
		return out
	}
	picked := make([]bool, n)
	add := func(i int) {
		if !picked[i] {
			picked[i] = true
			out = append(out, i)
		}
	}
	scores := s.scoresLocked(now)
	for i, sc := range scores {
		if !sc.Known {
			add(i)
		}
	}
	add(s.cur)
	byScore := make([]int, 0, n)
	for i, sc := range scores {
		if sc.Known && !sc.Down && i != s.cur {
			byScore = append(byScore, i)
		}
	}
	sort.SliceStable(byScore, func(a, b int) bool { return scores[byScore[a]].Score > scores[byScore[b]].Score })
	for _, i := range byScore[:min(smartCheckBest, len(byScore))] {
		add(i)
	}
	for k, added := 0, 0; k < n && added < smartCheckRotate; k++ {
		i := (s.checkNext + k) % n
		if !picked[i] {
			add(i)
			added++
		}
		s.checkNext = (i + 1) % n
	}
	return out
}

// check tests members concurrently (see checkSetLocked; all of them when
// all is set), records the results and then decides, so a round is judged
// as a whole.
func (s *smart) check(ctx context.Context, all bool) {
	s.mu.Lock()
	if s.checking {
		s.mu.Unlock()
		return
	}
	s.checking = true
	set := s.checkSetLocked(s.now(), all)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.checking = false
		s.mu.Unlock()
	}()
	type result struct {
		ms     uint16
		err    error
		tested bool
	}
	results := make([]result, len(s.members))
	var wg sync.WaitGroup
	slots := make(chan struct{}, smartCheckParallel)
	for _, i := range set {
		ob := s.members[i]
		wg.Add(1)
		go func(i int, ob adapter.Outbound) {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			tctx, cancel := context.WithTimeout(ctx, s.timeout)
			defer cancel()
			ms, err := urltest.URLTest(tctx, s.link, ob)
			results[i] = result{ms, err, true}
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
		if !r.tested {
			continue
		}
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

// carriesLocked says member i carries network.
func (s *smart) carries(i int, network string) bool {
	return slices.Contains(s.members[i].Network(), network)
}

// smartPlan is how one connection goes: the member to dial first, the
// runner-up to race or fall back to (-1: none), how long to wait for the
// first before racing, and the destination the results go to (nil when
// the connection has no destination to score).
type smartPlan struct {
	first, second int
	wait          time.Duration
	dest          *smartDest
}

// runnerUp is the best member other than not that carries network and is
// up: scored ones first, else the first one not down.
func (s *smart) runnerUp(scores []smartScore, not int, network string) int {
	best := -1
	for i, sc := range scores {
		if i == not || sc.Down || !sc.Known || !s.carries(i, network) {
			continue
		}
		if best < 0 || sc.Score > scores[best].Score {
			best = i
		}
	}
	if best >= 0 {
		return best
	}
	for i, sc := range scores {
		if i != not && !sc.Down && s.carries(i, network) {
			return i
		}
	}
	return -1
}

// plan picks the members for a new connection to destination key on
// network. A destination starts on the group's member and then keeps the
// member that scores best for it, moving like the group does (at once
// when its member is down for it, else after the cooldown to a clearly
// better one). Now and then a connection tries the runner-up instead.
func (s *smart) plan(key, network string) smartPlan {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Sub(s.lastUsed) >= s.idle() {
		s.poke()
	}
	s.lastUsed = now
	group := s.scoresLocked(now)
	if key == "" {
		first := s.pickLocked(network)
		if first < 0 {
			return smartPlan{first: -1, second: -1}
		}
		return smartPlan{first: first, second: s.runnerUp(group, first, network), wait: raceDelay(group[first].Latency)}
	}
	d := s.dests.get(key)
	// The destination's member is decided on its scores whatever the
	// network; a member that cannot carry this connection's network is
	// passed over for this connection only, so a UDP flow to a site never
	// moves where its TCP connections go (or the other way round).
	all := make([]smartScore, len(group))
	scores := make([]smartScore, len(group))
	for i := range group {
		all[i] = smartDestScore(group[i], d.hist[i], now)
		scores[i] = all[i]
		if !s.carries(i, network) {
			scores[i].Down = true
		}
	}
	if d.cur < 0 || d.cur >= len(all) {
		// A new destination starts on the group's member, and keeps it
		// for the cooldown unless it fails there.
		d.cur, d.switched = s.cur, now
	}
	if next, _ := smartDecide(d.cur, all, now, d.switched); next >= 0 && next != d.cur {
		d.cur, d.switched = next, now
	}
	p := smartPlan{first: d.cur, dest: d}
	if !s.carries(p.first, network) {
		if p.first = s.runnerUp(scores, -1, network); p.first < 0 {
			if p.first = s.pickLocked(network); p.first < 0 {
				return smartPlan{first: -1, second: -1}
			}
		}
	}
	p.second = s.runnerUp(scores, p.first, network)
	if p.second >= 0 && d.hasResults() && s.rnd() < smartExplore {
		p.first, p.second = p.second, p.first
	}
	p.wait = raceDelay(scores[p.first].Latency)
	return p
}

// result records a real connection through member i that took took, for
// the group and for its destination (d, when not nil). Connections the
// app closed or canceled say nothing about the member. A UDP "connection"
// opens without talking to the server, so only its failures count.
//
// A failure to a destination counts against the member there. In the
// group's run of failures it counts once per destination: failures to
// smartMaxFailures different destinations in a row take the member down
// everywhere, while a site that refuses it (however many connections the
// app opens to it) does not. It never counts in the member's success rate
// over the group: a line that one site refuses is no worse for the others.
func (s *smart) result(ctx context.Context, d *smartDest, i int, network string, took time.Duration, err error) {
	if err != nil && E.IsClosedOrCanceled(err) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	h := &s.hist[i]
	var r smartResult
	switch {
	case err != nil && d != nil:
		s.logger.ErrorContext(ctx, err)
		if !slices.Contains(h.failDests, d.key) {
			h.failDests = append(h.failDests, d.key)
			if len(h.failDests) > 2*smartMaxFailures {
				h.failDests = h.failDests[1:]
			}
			h.failures++
		}
		d.history(i).add(smartResult{at: now})
		s.decideLocked(now)
		return
	case err != nil:
		s.logger.ErrorContext(ctx, err)
		r = smartResult{at: now}
	case network == N.NetworkUDP:
		h.failures, h.failDests = 0, nil
		if d != nil {
			d.history(i).failures = 0
		}
		return
	default:
		r = smartResult{at: now, ok: true, ms: int(took.Milliseconds())}
	}
	h.add(r)
	if d != nil {
		d.history(i).add(r)
	}
	s.decideLocked(now)
}

// rate records the download speed of a long connection through member i.
func (s *smart) rate(d *smartDest, i int, bps float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := smartRate{at: s.now(), bps: bps}
	s.hist[i].addRate(r)
	if d != nil {
		d.history(i).addRate(r)
	}
}

// smartConn counts what a TCP connection reads and, when it closes,
// reports the fastest burst it saw: reads arriving back to back (no pause
// of smartBurstGap) for at least smartBurstTime that moved at least
// smartRateBytes. A connection the app reads slowly or that sits idle
// (a websocket, a push channel) has no such burst and reports nothing, so
// only the line's speed is measured, not the app's pace. Counting goes
// through sing's counter conn, so copying keeps its fast paths.
type smartConn struct {
	*bufio.CounterConn
	mu          sync.Mutex
	start, last time.Time // the current burst
	n           int64     // bytes in it after its first read
	best        float64   // bytes/s of the fastest burst so far
	once        sync.Once
	done        func(bps float64)
}

func (s *smart) wrap(conn net.Conn, d *smartDest, i int) net.Conn {
	c := &smartConn{done: func(bps float64) { s.rate(d, i, bps) }}
	c.CounterConn = bufio.NewCounterConn(conn, []N.CountFunc{c.count}, nil)
	return c
}

func (c *smartConn) count(n int64) { c.countAt(time.Now(), n) }

func (c *smartConn) countAt(now time.Time, n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.start.IsZero() || now.Sub(c.last) >= smartBurstGap {
		// A new burst: its first read only marks the start (those bytes
		// arrived before it).
		c.start, c.last, c.n = now, now, 0
		return
	}
	c.n += n
	c.last = now
	if d := now.Sub(c.start); d >= smartBurstTime && c.n >= smartRateBytes {
		c.best = max(c.best, float64(c.n)/d.Seconds())
	}
}

func (c *smartConn) Close() error {
	c.once.Do(func() {
		c.mu.Lock()
		best := c.best
		c.mu.Unlock()
		if best > 0 {
			c.done(best)
		}
	})
	return c.CounterConn.Close()
}

// smartDialed is one dial's outcome.
type smartDialed struct {
	i    int
	conn net.Conn
	err  error
	took time.Duration
}

// race dials p.first and, when it has not connected after p.wait (or
// failed before that), p.second too. The first connection that opens is
// used; the other is closed when it opens, and its outcome recorded (as
// slower, or as a failure when it failed). The dial contexts are never
// canceled, so a connection that opens keeps working.
func (s *smart) race(ctx context.Context, network string, dest M.Socksaddr, p smartPlan) (net.Conn, error) {
	nw := N.NetworkName(network)
	out := make(chan smartDialed, 2)
	dial := func(i int, c context.Context) {
		start := time.Now()
		conn, err := s.members[i].DialContext(c, network, dest)
		out <- smartDialed{i, conn, err, time.Since(start)}
	}
	go dial(p.first, ctx)
	started, received := 1, 0
	timer := time.NewTimer(p.wait)
	defer timer.Stop()
	startSecond := func() {
		if started == 1 {
			started = 2
			go dial(p.second, context.WithoutCancel(ctx))
		}
	}
	// The rest, after the connection was decided: close what opens and
	// record every outcome.
	drain := func(pending int) {
		for range pending {
			r := <-out
			s.result(ctx, p.dest, r.i, nw, r.took, r.err)
			if r.err == nil {
				_ = r.conn.Close()
			}
		}
	}
	errs := map[int]error{}
	for {
		select {
		case r := <-out:
			received++
			s.result(ctx, p.dest, r.i, nw, r.took, r.err)
			if r.err == nil {
				if pending := started - received; pending > 0 {
					go drain(pending)
				}
				return s.wrap(r.conn, p.dest, r.i), nil
			}
			errs[r.i] = r.err
			if started == 1 && ctx.Err() == nil {
				startSecond() // the first failed before the race began
				continue
			}
			if received < started {
				continue
			}
			if err, ok := errs[p.first]; ok {
				return nil, err
			}
			return nil, r.err
		case <-timer.C:
			startSecond()
		case <-ctx.Done():
			go drain(started - received)
			return nil, ctx.Err()
		}
	}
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
		m := core.MemberScore{Score: int(sc.Score + 0.5), Samples: sc.Samples, Down: sc.Down, DownReason: sc.DownCode, Failures: sc.Failures}
		if sc.Known {
			m.SuccessRate = math.Round(sc.Success*100) / 100
			m.LatencyMS = int(sc.Latency + 0.5)
			m.Few = sc.Few()
		}
		out[s.tags[i]] = m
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
	s.check(ctx, true)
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
	p := s.plan(smartDestKey(adapter.ContextFrom(ctx), dest), nw)
	if p.first < 0 {
		return nil, E.New("missing supported outbound")
	}
	if nw == N.NetworkTCP && smartRacing && p.second >= 0 {
		return s.race(ctx, network, dest, p)
	}
	start := time.Now()
	conn, err := s.members[p.first].DialContext(ctx, network, dest)
	s.result(ctx, p.dest, p.first, nw, time.Since(start), err)
	if err != nil || nw != N.NetworkTCP {
		return conn, err
	}
	return s.wrap(conn, p.dest, p.first), nil
}

// ListenPacket implements adapter.Outbound.
func (s *smart) ListenPacket(ctx context.Context, dest M.Socksaddr) (net.PacketConn, error) {
	p := s.plan(smartDestKey(adapter.ContextFrom(ctx), dest), N.NetworkUDP)
	if p.first < 0 {
		return nil, E.New("missing supported outbound")
	}
	conn, err := s.members[p.first].ListenPacket(ctx, dest)
	s.result(ctx, p.dest, p.first, N.NetworkUDP, 0, err)
	return conn, err
}
