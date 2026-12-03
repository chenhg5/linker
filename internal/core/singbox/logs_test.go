package singbox

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/chenhg5/linker/internal/core"
)

// The sink gets the box's lines of every level, even below the config's
// level, as plain text: no colors, no level or time prefix.
func TestLogSink(t *testing.T) {
	var mu sync.Mutex
	var lines []core.LogLine
	c := New()
	c.SetLogSink(func(l core.LogLine) {
		mu.Lock()
		lines = append(lines, l)
		mu.Unlock()
	})
	cfg := fmt.Sprintf(`{"log": {"level": "error"}, "inbounds": [{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": %d}], "outbounds": [{"type": "direct"}]}`, freePort(t))
	if err := c.Start([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	var info bool
	for _, l := range lines {
		if strings.ContainsAny(l.Text, "\x1b\n") || strings.HasPrefix(l.Text, "INFO") || l.Time.IsZero() {
			t.Errorf("not clean: %q", l.Text)
		}
		info = info || l.Level == "info" && strings.Contains(l.Text, "mixed-in")
	}
	if !info {
		t.Fatalf("no info line about the inbound in %d lines: %+v", len(lines), lines)
	}
	// Stopped sink: nothing more.
	c.SetLogSink(nil)
}

func TestCleanLogText(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[36mINFO\x1b[0m[0003] inbound/mixed[in]: started\n": "inbound/mixed[in]: started",
		"+0800 2026-12-03 10:00:00 WARN dns: slow":               "dns: slow",
		"plain text": "plain text",
	} {
		if got := cleanLogText(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
