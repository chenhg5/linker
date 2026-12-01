package daemon

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// Speed-picked groups (Group.Pick "speed") stay on the member that
// downloads fastest. Latency alone misleads: a line can answer a tiny test
// quickly and still be slow for real pages. Each check tests latency of
// every member, then downloads SpeedBytes through the quickest few.
var (
	SpeedURLs  = []string{"https://speed.cloudflare.com/__down?bytes=1048576", "http://cachefly.cachefly.net/1mb.test"}
	SpeedBytes = int64(1 << 20)
	SpeedTop   = 4
	SpeedEvery = time.Hour
)

type speedState struct {
	mu     sync.Mutex
	speeds map[string]api.Speed
	groups map[string]string
	last   time.Time
	dirty  bool
}

func (st *speedState) markDirty() {
	st.mu.Lock()
	st.dirty = true
	st.mu.Unlock()
}

// Speeds returns the last measurements.
func (s *Service) Speeds() api.SpeedPick {
	s.speed.mu.Lock()
	defer s.speed.mu.Unlock()
	out := api.SpeedPick{Groups: map[string]string{}, Speeds: map[string]api.Speed{}}
	for k, v := range s.speed.groups {
		out.Groups[k] = v
	}
	for k, v := range s.speed.speeds {
		out.Speeds[k] = v
	}
	return out
}

// PickBySpeed measures and moves every speed-picked group to its fastest
// member.
func (s *Service) PickBySpeed(ctx context.Context) (api.SpeedPick, error) {
	dl, ok := s.core.(core.Downloader)
	if !ok {
		return api.SpeedPick{}, errorf(api.CodeUnsupported, "", "this core cannot measure download speed")
	}
	if !s.core.Running() {
		return api.SpeedPick{}, errorf(api.CodeUnavailable, "turn Linker on first", "Linker is off")
	}
	s.mu.Lock()
	r, err := s.resolve(s.prof)
	testURL := s.prof.TestURL
	s.mu.Unlock()
	if err != nil {
		return api.SpeedPick{}, errorf(api.CodeInvalid, "", "%v", err)
	}
	measured := map[string]api.Speed{}
	picks := map[string]string{}
	for _, g := range r.Groups {
		if g.Pick != profile.PickSpeed {
			continue
		}
		var cands []string
		for _, m := range g.Members {
			if m != profile.PolicyDirect && m != profile.PolicyReject {
				cands = append(cands, m)
			}
		}
		if len(cands) == 0 {
			continue
		}
		delays, err := s.core.Test(ctx, cands, testURL, 4*time.Second)
		if err != nil {
			continue
		}
		var up []core.Delay
		for _, d := range delays {
			if d.Error == "" && d.MS > 0 {
				up = append(up, d)
			}
		}
		if len(up) == 0 {
			continue
		}
		sort.Slice(up, func(i, j int) bool { return up[i].MS < up[j].MS })
		if len(up) > SpeedTop {
			up = up[:SpeedTop]
		}
		best, bestBPS := up[0].Name, int64(-1)
		for _, d := range up {
			sp, ok := measured[d.Name]
			if !ok {
				sp = measureSpeed(ctx, dl, d.Name)
				sp.MS = d.MS
				measured[d.Name] = sp
			}
			if sp.BPS > bestBPS {
				best, bestBPS = d.Name, sp.BPS
			}
		}
		picks[g.Name] = best
		if err := s.core.Select(g.Name, best); err == nil {
			s.mu.Lock()
			if s.st.Selected == nil {
				s.st.Selected = map[string]string{}
			}
			s.st.Selected[g.Name] = best
			s.saveState()
			s.mu.Unlock()
			// Connections still on a slower member move to the new one.
			group := g.Name
			s.closeConns(func(c core.Connection) bool {
				return through(group)(c) && !slices.Contains(c.Chain, best)
			})
		}
	}
	s.speed.mu.Lock()
	if s.speed.speeds == nil {
		s.speed.speeds = map[string]api.Speed{}
	}
	for k, v := range measured {
		s.speed.speeds[k] = v
	}
	s.speed.groups = picks
	s.speed.last = time.Now()
	s.speed.mu.Unlock()
	return s.Speeds(), nil
}

func measureSpeed(ctx context.Context, dl core.Downloader, node string) api.Speed {
	sp := api.Speed{CheckedAt: time.Now().UTC()}
	var lastErr error
	for _, u := range SpeedURLs {
		dctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		n, took, err := dl.Download(dctx, node, u, SpeedBytes)
		cancel()
		if err == nil && n > 0 && took > 0 {
			sp.BPS = int64(float64(n) / took.Seconds())
			return sp
		}
		lastErr = err
	}
	if lastErr != nil {
		sp.Error = shortError(lastErr)
	}
	return sp
}

// PickBySpeedLoop re-picks after the core starts or reloads, and hourly,
// while any speed-picked group exists. It costs about SpeedTop MB a run.
func (s *Service) PickBySpeedLoop(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !s.core.Running() {
			continue
		}
		s.speed.mu.Lock()
		due := s.speed.dirty || time.Since(s.speed.last) > SpeedEvery
		s.speed.mu.Unlock()
		if !due {
			continue
		}
		s.mu.Lock()
		has := false
		for _, g := range s.prof.Groups {
			has = has || g.Pick == profile.PickSpeed
		}
		s.mu.Unlock()
		s.speed.mu.Lock()
		s.speed.dirty = false
		if !has {
			s.speed.last = time.Now()
		}
		s.speed.mu.Unlock()
		if has {
			pctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			_, _ = s.PickBySpeed(pctx)
			cancel()
		}
	}
}
