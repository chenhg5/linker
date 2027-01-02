package daemon

import (
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// A line picked by hand in a select group can stop answering, and unlike an
// automatic group nothing moves off it. lineWatch notices from the
// connections apps make anyway (sampleUsage sees them), so it sends nothing
// of its own: each one is a check of the line it went through. The line is
// down when lineDownFails connections in a row failed, to lineDownSites
// different sites and over at least lineDownSpan, with nothing received
// through it in between.
//
// That must be the line's fault, not the network's: a failure only counts
// when something got an answer another way (directly, or through another
// line) within lineOtherReply before it. Offline, nothing does.
const (
	lineDownFails  = 5
	lineDownSites  = 3
	lineDownSpan   = 20 * time.Second
	lineOtherReply = 5 * time.Second
	// A connection that ended without an answer or a clear reason counts
	// only after this long: apps often drop one of several they race.
	lineNoReply = 3 * time.Second
	// One still open without an answer counts after this long: when the
	// server drops everything, it can stay open long after the app gave up.
	lineOpenNoReply = 10 * time.Second
)

type lineRun struct {
	fails       int
	sites       map[string]bool // at most lineDownSites
	first, last time.Time
	groups      map[string]int // the group the line was picked in -> failures
}

type lineWatch struct {
	mu      sync.Mutex
	since   time.Time            // connections from before do not count
	replied map[string]time.Time // line (or DIRECT) -> when bytes last came back, kept for lineOtherReply
	runs    map[string]*lineRun  // line -> its failures in a row
	// told are the lines already reported, until they answer again.
	told map[string]bool
	// counted are the open connections that count as failed already.
	counted map[string]bool
}

// reset forgets the failures so far (the core stopped, the computer slept,
// the network changed): they may have had another cause.
func (w *lineWatch) reset(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.since, w.runs, w.replied = now, nil, nil
}

// answered records that line got an answer.
func (w *lineWatch) answered(line string, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.answeredLocked(line, now)
}

func (w *lineWatch) answeredLocked(line string, now time.Time) {
	if w.replied == nil {
		w.replied = map[string]time.Time{}
	}
	w.replied[line] = now
	delete(w.runs, line)
	delete(w.told, line)
}

// received notes that c got bytes since the last look.
func (w *lineWatch) received(c core.Connection, now time.Time) {
	switch viaOf(c.Chain) {
	case api.ViaDirect:
		// Only from the internet: the LAN answers while offline too.
		if a, err := netip.ParseAddr(c.DestIP); err != nil || !a.Unmap().IsGlobalUnicast() || a.Unmap().IsPrivate() {
			return
		}
	case api.ViaProxy:
	default:
		return
	}
	w.answered(c.Chain[len(c.Chain)-1], now)
}

// failed counts the failures among the connections that are open and those
// that ended, after received was told about the bytes of this look.
func (w *lineWatch) failed(open, closed []core.Connection, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for line, at := range w.replied {
		if now.Sub(at) > lineOtherReply {
			delete(w.replied, line)
		}
	}
	var failed []core.Connection
	for _, c := range closed {
		if !w.counted[c.ID] && connFailed(c) {
			failed = append(failed, c)
		}
	}
	counted := map[string]bool{}
	for _, c := range open {
		if c.Network != "tcp" || c.Upload == 0 || c.Download > 0 || now.Sub(c.Start) < lineOpenNoReply {
			continue
		}
		counted[c.ID] = true
		if !w.counted[c.ID] {
			failed = append(failed, c)
		}
	}
	if open != nil { // nil: nothing open, or the look failed
		w.counted = counted
	}
	for _, c := range failed {
		if len(c.Chain) < 2 || viaOf(c.Chain) != api.ViaProxy || c.Start.Before(w.since) {
			continue
		}
		line := c.Chain[len(c.Chain)-1]
		if _, ok := w.replied[line]; ok || len(w.replied) == 0 {
			continue // it answers, or nothing else does either
		}
		r := w.runs[line]
		if r == nil {
			r = &lineRun{sites: map[string]bool{}, groups: map[string]int{}, first: now}
			if w.runs == nil {
				w.runs = map[string]*lineRun{}
			}
			w.runs[line] = r
		}
		r.fails++
		r.last = now
		r.groups[c.Chain[len(c.Chain)-2]]++
		if len(r.sites) < lineDownSites {
			site := siteOf(c.Host)
			if site == "" {
				site = c.Host + c.DestIP
			}
			r.sites[site] = true
		}
	}
}

// connFailed says whether a closed connection failed on its way through a
// line. UDP is left out: many lines do not carry it, and it has no answer
// to miss.
func connFailed(c core.Connection) bool {
	if c.Network != "tcp" || c.Download > 0 {
		return false
	}
	switch c.ErrorCode {
	case api.ReasonConnIPv6Off:
		return false // Linker refused it
	case "":
		return c.Upload > 0 && c.End.Sub(c.Start) >= lineNoReply
	case api.ReasonConnTimeout, api.ReasonConnRefused, api.ReasonConnDNS, api.ReasonConnTLS, api.ReasonConnClosed, api.ReasonConnUnreachable:
		return true
	}
	return c.End.Sub(c.Start) >= lineNoReply
}

// down are the lines that are down and were not reported yet, with the
// groups they were used through.
func (w *lineWatch) down() map[string]map[string]int {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out map[string]map[string]int
	for line, r := range w.runs {
		if w.told[line] || r.fails < lineDownFails || len(r.sites) < lineDownSites || r.last.Sub(r.first) < lineDownSpan {
			continue
		}
		if out == nil {
			out = map[string]map[string]int{}
		}
		out[line] = r.groups
	}
	return out
}

// tell marks line as reported, unless it answered meanwhile.
func (w *lineWatch) tell(line string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.runs[line] == nil || w.told[line] {
		return false
	}
	if w.told == nil {
		w.told = map[string]bool{}
	}
	w.told[line] = true
	return true
}

// drop forgets a line's failures: no group is on it any more.
func (w *lineWatch) drop(line string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.runs, line)
}

// checkLines reports a hand-picked line that is down, once, naming the
// group to move off it. Linker never moves the group by itself.
func (s *Service) checkLines() {
	down := s.lines.down()
	if len(down) == 0 {
		return
	}
	// No s.mu: asking the core can be a call to Linker Helper (see Status).
	groups, err := s.liveGroups(s.core.Running())
	if err != nil || len(groups) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	main := mainGroupOf(s.prof)
	auto := map[string]bool{} // groups Linker picks for
	for _, g := range s.prof.Groups {
		auto[g.Name] = g.Pick != ""
	}
	for line, used := range down {
		pick := ""
		for _, g := range groups {
			if g.Type != profile.GroupSelect || g.Selected != line || used[g.Name] == 0 || auto[g.Name] {
				continue
			}
			if pick == "" || g.Name == main || pick != main && used[g.Name] > used[pick] {
				pick = g.Name
			}
		}
		if pick == "" {
			s.lines.drop(line)
			continue
		}
		if s.lines.tell(line) {
			s.eventCode("select", sum(api.EvSelectedDown, "%s: %s, picked by hand, keeps failing", "group", pick, "node", line))
		}
	}
}

// SelectFastest is Select with fastest: it tests the group's members and
// picks the one that answers first. Lines go before groups, so a choice
// made by hand stays one; DIRECT and REJECT are never picked.
func (s *Service) SelectFastest(ctx context.Context, req api.SelectRequest) (api.Change, error) {
	if req.Member != "" {
		return api.Change{}, errorf(api.CodeBadRequest, "give a member or fastest", "fastest picks the member")
	}
	s.mu.Lock()
	r, err := s.resolve(s.layered())
	s.mu.Unlock()
	if err != nil {
		return api.Change{}, errorf(api.CodeInvalid, "", "%v", err)
	}
	g, err := selectGroup(r, req.Group)
	if err != nil {
		return api.Change{}, err
	}
	names := lines(g)
	if len(names) > 0 {
		res, err := s.Test(ctx, api.TestRequest{Names: names})
		if err != nil {
			return api.Change{}, err
		}
		up := slices.DeleteFunc(res.Results, func(d core.Delay) bool { return d.Error != "" })
		i := slices.IndexFunc(up, func(d core.Delay) bool { _, isGroup := r.Group(d.Name); return !isGroup })
		if len(up) > 0 {
			req.Member, req.Fastest = up[max(i, 0)].Name, false
			return s.Select(req)
		}
	}
	return api.Change{}, reason(errorf(api.CodeUnavailable, "check the network, or update the subscription", "no line of %s answered", req.Group), api.ReasonGroupNoAnswer, "name", req.Group)
}

// selectGroup finds the select group name.
func selectGroup(r *profile.Resolved, name string) (profile.ResolvedGroup, error) {
	g, ok := r.Group(name)
	if !ok {
		return g, reason(errorf(api.CodeNotFound, "`linker group list` shows groups", "no group %q", name), api.ReasonGroupNotFound, "name", name)
	}
	if g.Type != profile.GroupSelect {
		return g, errorf(api.CodeInvalid, "url-test groups pick automatically", "group %q is %s", name, g.Type)
	}
	return g, nil
}
