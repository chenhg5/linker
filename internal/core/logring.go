package core

import "sync"

// LogRing keeps the latest log lines, each numbered: a reader asks for
// the lines after the last number it saw. It is what a core's sink can
// feed when someone else reads the lines later (the Linker Helper).
type LogRing struct {
	mu    sync.Mutex
	max   int
	lines []NumberedLine
	next  int64
}

// NumberedLine is a LogLine with its number in the ring.
type NumberedLine struct {
	ID int64 `json:"id"`
	LogLine
}

// NewLogRing keeps at most max lines.
func NewLogRing(max int) *LogRing { return &LogRing{max: max, next: 1} }

// Add appends l, dropping the oldest line when full.
func (r *LogRing) Add(l LogLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, NumberedLine{ID: r.next, LogLine: l})
	r.next++
	if len(r.lines) > r.max {
		r.lines = append(r.lines[:0], r.lines[len(r.lines)-r.max:]...)
	}
}

// Since returns the lines numbered above since, oldest first, and the
// number to ask from next time. A since beyond the ring (it restarted)
// returns every line.
func (r *LogRing) Since(since int64) ([]NumberedLine, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if since >= r.next {
		since = 0
	}
	var out []NumberedLine
	for _, l := range r.lines {
		if l.ID > since {
			out = append(out, l)
		}
	}
	return out, r.next - 1
}
