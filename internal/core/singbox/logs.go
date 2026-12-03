package singbox

import (
	"regexp"
	"strings"
	"time"

	"github.com/sagernet/sing-box/log"

	"github.com/chenhg5/linker/internal/core"
)

// SetLogSink implements core.LogSource: every log line of the running
// box, whatever its level, goes to fn.
func (c *Core) SetLogSink(fn func(core.LogLine)) {
	if fn == nil {
		c.sink.Store(nil)
		return
	}
	c.sink.Store(&fn)
}

// logWriter is the box's platform log writer: it passes lines on to the
// core's sink.
type logWriter struct{ c *Core }

func (w logWriter) WriteMessage(level log.Level, message string) {
	fn := w.c.sink.Load()
	if fn == nil {
		return
	}
	(*fn)(core.LogLine{Time: time.Now(), Level: log.FormatLevel(level), Text: cleanLogText(message)})
}

var (
	ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	// "INFO[0012] " or "+0800 2026-12-03 ... INFO " before the message.
	levelPrefix = regexp.MustCompile(`^(?:[+-]\d{4} \S+ \S+ )?(?:TRACE|DEBUG|INFO|WARN|ERROR|FATAL|PANIC)(?:\[\d+\])? `)
)

func cleanLogText(s string) string {
	s = ansi.ReplaceAllString(s, "")
	s = levelPrefix.ReplaceAllString(s, "")
	return strings.TrimRight(s, "\r\n")
}
