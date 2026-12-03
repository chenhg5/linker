package dual

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

// logRemote is a helper whose log can be read after a cursor.
type logRemote struct {
	fake
	ring *core.LogRing
}

func (r *logRemote) Logs(_ context.Context, since int64) ([]core.NumberedLine, int64, error) {
	l, n := r.ring.Since(since)
	return l, n, nil
}

// In enhanced mode the helper's lines are read and passed on, each once;
// in normal mode they are not read.
func TestHelperLogsFollowEnhancedMode(t *testing.T) {
	old := LogPollInterval
	LogPollInterval = 10 * time.Millisecond
	defer func() { LogPollInterval = old }()
	remote := &logRemote{ring: core.NewLogRing(100)}
	d := New(&fake{}, remote)
	var mu sync.Mutex
	var got []string
	d.SetLogSink(func(l core.LogLine) {
		mu.Lock()
		got = append(got, l.Text)
		mu.Unlock()
	})
	defer d.SetLogSink(nil)
	remote.ring.Add(core.LogLine{Text: "while local"})
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if len(got) != 0 {
		t.Fatalf("read in normal mode: %v", got)
	}
	mu.Unlock()
	if err := d.UseRemote(true); err != nil {
		t.Fatal(err)
	}
	remote.ring.Add(core.LogLine{Text: "in enhanced mode"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != "while local" || got[1] != "in enhanced mode" {
		t.Fatalf("got %v", got)
	}
}
