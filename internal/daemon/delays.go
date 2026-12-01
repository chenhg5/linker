package daemon

import (
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

// delayTTL is how long a latency measurement stays shown.
const delayTTL = 10 * time.Minute

// delayCache remembers the last latency test of each node or group (from
// Service.Test), in memory, so the menu bar and the window can show it
// without measuring again. Tests run concurrently: guarded by mu.
type delayCache struct {
	mu   sync.Mutex
	last map[string]api.NodeDelay
}

func (c *delayCache) record(ds []core.Delay, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[string]api.NodeDelay{}
	}
	for _, d := range ds {
		c.last[d.Name] = api.NodeDelay{MS: d.MS, Error: d.Error, At: at}
	}
}

// fresh returns the measurements younger than delayTTL at now, dropping
// older ones.
func (c *delayCache) fresh(now time.Time) map[string]api.NodeDelay {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]api.NodeDelay{}
	for n, d := range c.last {
		if now.Sub(d.At) > delayTTL {
			delete(c.last, n)
			continue
		}
		out[n] = d
	}
	return out
}

// Delays returns the latency of each node or group tested in the last ten
// minutes (GET /v1/delays), by name.
func (s *Service) Delays() api.Delays {
	return api.Delays{Delays: s.delays.fresh(time.Now())}
}
