package daemon

import (
	"strings"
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
		c.last[d.Name] = api.NodeDelay{MS: d.MS, Error: d.Error, ErrorCode: d.ErrorCode, At: at}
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

// delayReason says what kind of failure a latency test error is, from
// the message the core gives (Go's and sing-box's error texts; the helper
// passes them on as text).
func delayReason(msg string) string {
	m := strings.ToLower(msg)
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(m, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("no such host", "lookup ", "server misbehaving"):
		return api.ReasonDelayDNS // also a lookup that timed out
	case has("deadline exceeded", "timeout", "timed out"):
		return api.ReasonDelayTimeout
	case has("connection refused", "actively refused"):
		return api.ReasonDelayRefused
	case has("tls:", "x509", "certificate", "handshake"):
		return api.ReasonDelayTLS
	case has("eof", "connection reset", "broken pipe", "forcibly closed", "closed"):
		return api.ReasonDelayClosed
	}
	return api.ReasonDelayFailed
}

// Delays returns the latency of each node or group tested in the last ten
// minutes (GET /v1/delays), by name.
func (s *Service) Delays() api.Delays {
	return api.Delays{Delays: s.delays.fresh(time.Now())}
}
