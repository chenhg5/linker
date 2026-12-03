package dual

import (
	"context"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

// logPuller is a remote core whose log lines can be read after a cursor
// (remote.Client).
type logPuller interface {
	Logs(ctx context.Context, since int64) ([]core.NumberedLine, int64, error)
}

// LogPollInterval is how often the helper's log is read while it runs the core.
var LogPollInterval = time.Second

// SetLogSink implements core.LogSource: the local core passes its lines
// straight on; the helper's are read every LogPollInterval while
// enhanced mode is on.
func (d *Core) SetLogSink(fn func(core.LogLine)) {
	if ls, ok := d.Local.(core.LogSource); ok {
		ls.SetLogSink(fn)
	}
	p, ok := d.Remote.(logPuller)
	d.mu.Lock()
	d.sink = fn
	start := ok && fn != nil && !d.polling
	d.polling = d.polling || start
	d.mu.Unlock()
	if start {
		go d.pollLogs(p, LogPollInterval)
	}
}

func (d *Core) pollLogs(p logPuller, every time.Duration) {
	var since int64
	for {
		time.Sleep(every)
		d.mu.Lock()
		remote, sink := d.remote, d.sink
		d.mu.Unlock()
		if sink == nil {
			d.mu.Lock()
			d.polling = false
			d.mu.Unlock()
			return
		}
		if !remote {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		lines, next, err := p.Logs(ctx, since)
		cancel()
		if err != nil {
			// An earlier helper has no /logs, or it is restarting: try later.
			continue
		}
		if next < since {
			// The helper restarted: its lines are numbered from 1 again.
			lines, next, err = p.Logs(context.Background(), 0)
			if err != nil {
				continue
			}
		}
		for _, l := range lines {
			sink(l.LogLine)
		}
		since = next
	}
}
