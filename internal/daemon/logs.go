package daemon

import (
	"bufio"
	"context"
	"io"
	"log"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// Linker keeps the latest log lines of the core and of itself in memory,
// for the Logs page, `linker log` and the diagnostics export. Lines are
// redacted as they come in: what the buffer holds can be shown and
// exported as it is.

// LogLevels are the levels, most detailed first. A level keeps its own
// lines and those after it.
var LogLevels = []string{"trace", "debug", "info", "warn", "error"}

// DefaultLogLevel is the level without a setting.
const DefaultLogLevel = "info"

// Buffer bounds.
const (
	logMaxLines = 2000
	logMaxBytes = 1 << 20
)

func logRank(level string) int {
	switch level {
	case "fatal", "panic":
		return len(LogLevels)
	}
	if i := slices.Index(LogLevels, level); i >= 0 {
		return i
	}
	return slices.Index(LogLevels, DefaultLogLevel)
}

// logRing is the buffer: numbered lines, the oldest dropped first.
type logRing struct {
	mu    sync.Mutex
	lines []api.LogEntry
	bytes int
	next  int64
	subs  map[chan struct{}]struct{}
}

func newLogRing() *logRing { return &logRing{next: 1, subs: map[chan struct{}]struct{}{}} }

func (r *logRing) add(e api.LogEntry) {
	r.mu.Lock()
	e.ID = r.next
	r.next++
	r.lines = append(r.lines, e)
	r.bytes += len(e.Text)
	drop := 0
	for len(r.lines)-drop > logMaxLines || r.bytes > logMaxBytes && len(r.lines)-drop > 1 {
		r.bytes -= len(r.lines[drop].Text)
		drop++
	}
	if drop > 0 {
		r.lines = append(r.lines[:0], r.lines[drop:]...)
	}
	for c := range r.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
	r.mu.Unlock()
}

// query returns up to limit lines after since that pass the filters,
// the latest ones, oldest first; and the cursor to ask from next.
func (r *logRing) query(since int64, level, source, q string, limit int) ([]api.LogEntry, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	min := logRank(level)
	q = strings.ToLower(q)
	out := []api.LogEntry{}
	for i := len(r.lines) - 1; i >= 0 && len(out) < limit; i-- {
		e := r.lines[i]
		if e.ID <= since {
			break
		}
		if logRank(e.Level) < min || source != "" && e.Source != source || q != "" && !strings.Contains(strings.ToLower(e.Text), q) {
			continue
		}
		out = append(out, e)
	}
	slices.Reverse(out)
	return out, r.next - 1
}

// subscribe returns a channel that is signalled when a line comes in, and
// a function that ends the subscription.
func (r *logRing) subscribe() (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	r.mu.Lock()
	r.subs[c] = struct{}{}
	r.mu.Unlock()
	return c, func() {
		r.mu.Lock()
		delete(r.subs, c)
		r.mu.Unlock()
	}
}

// logState is what a line needs on its way in, read without s.mu: lines
// are written while it is held, too.
type logState struct {
	rank   atomic.Int32
	mu     sync.Mutex
	secret *strings.Replacer
}

// logLevel is the level in force: LINKER_CORE_LOG, else the setting,
// else DefaultLogLevel.
func (s *Service) logLevel() string {
	if v := os.Getenv("LINKER_CORE_LOG"); slices.Contains(LogLevels, v) {
		return v
	}
	if slices.Contains(LogLevels, s.st.LogLevel) {
		return s.st.LogLevel
	}
	return DefaultLogLevel
}

// applyLogLevel makes the level in force the buffer's filter. Callers
// hold s.mu (or own s alone, in New).
func (s *Service) applyLogLevel() { s.logState.rank.Store(int32(logRank(s.logLevel()))) }

// addLog redacts and keeps a line, if its level passes.
func (s *Service) addLog(source, level, text string, at time.Time) {
	if logRank(level) < int(s.logState.rank.Load()) || strings.TrimSpace(text) == "" {
		return
	}
	s.logState.mu.Lock()
	rep := s.logState.secret
	s.logState.mu.Unlock()
	s.logs.add(api.LogEntry{Time: at.UTC(), Level: level, Source: source, Text: redactLog(text, rep)})
}

// maskLogURL keeps an address with nothing after its host (Linker's own
// "API on http://127.0.0.1:9097") and masks every other one: a path or
// query may hold a token.
func maskLogURL(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.User == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "" {
		return raw
	}
	return MaskURL(raw)
}

var shareLinkUser = regexp.MustCompile(`\b([a-z][a-z0-9+.-]*://)[^\s/@"'<>]+@`)

// redactLog masks secrets in a log line: every http(s) URL down to its
// host, the user part of any other link (share links carry the UUID or
// password there), and the known secrets wherever they appear.
func redactLog(text string, known *strings.Replacer) string {
	text = anyURL.ReplaceAllStringFunc(text, maskLogURL)
	text = shareLinkUser.ReplaceAllString(text, "${1}***@")
	if known != nil {
		text = known.Replace(text)
	}
	return text
}

// updateLogSecrets refreshes the secrets lines are masked with: node
// passwords, UUIDs and keys (profile and subscriptions), share links, and
// subscription URLs with their tokens. Callers hold s.mu.
func (s *Service) updateLogSecrets() {
	var parts []string
	add := func(n profile.ProxyEntry) {
		if r, err := n.Resolve(); err == nil {
			parts = append(parts, r.Secrets()...)
		}
		parts = append(parts, n.Secrets()...)
		if n.URI != "" {
			parts = append(parts, n.URI)
		}
	}
	if s.prof != nil {
		for _, e := range s.prof.Proxies {
			add(e)
		}
		for _, sub := range s.prof.Subscriptions {
			parts = append(parts, urlSecretParts(sub.URL)...)
		}
	}
	for _, c := range s.subs {
		for _, n := range c.Nodes {
			parts = append(parts, n.Secrets()...)
		}
	}
	// Longest first; very short values would mask ordinary words.
	parts = slices.DeleteFunc(parts, func(p string) bool { return len(p) < 4 })
	sort.Slice(parts, func(i, j int) bool { return len(parts[i]) > len(parts[j]) })
	parts = slices.Compact(parts)
	var rep *strings.Replacer
	if len(parts) > 0 {
		pairs := make([]string, 0, 2*len(parts))
		for _, p := range parts {
			pairs = append(pairs, p, "***")
		}
		rep = strings.NewReplacer(pairs...)
	}
	s.logState.mu.Lock()
	s.logState.secret = rep
	s.logState.mu.Unlock()
}

// coreLogSink is what the core hands its lines to.
func (s *Service) coreLogSink(l core.LogLine) { s.addLog("core", l.Level, l.Text, l.Time) }

// LinkerLogWriter is an io.Writer for Linker's own log (the log
// package's output): each line becomes a "linker" line.
func (s *Service) LinkerLogWriter() io.Writer {
	pr, pw := io.Pipe()
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			text := logStamp.ReplaceAllString(sc.Text(), "")
			s.addLog("linker", linkerLevel(text), text, time.Now())
		}
	}()
	return pw
}

// logStamp is the log package's date and time before a message.
var logStamp = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(\.\d+)? `)

// linkerLevel guesses the level of one of Linker's own lines.
func linkerLevel(text string) string {
	t := strings.ToLower(text)
	switch {
	case strings.Contains(t, "panic") || strings.Contains(t, "fatal"):
		return "error"
	case strings.Contains(t, "error") || strings.Contains(t, "failed") || strings.Contains(t, "refused") || strings.Contains(t, "cannot"):
		return "warn"
	}
	return "info"
}

// CaptureLog sends Linker's own log to s's buffer too, keeping where it
// went (stderr, or the app's app.log). The daemon and the app call it
// once; tests need not.
func CaptureLog(s *Service) {
	log.SetOutput(io.MultiWriter(log.Writer(), s.LinkerLogWriter()))
}

// Logs answers GET /v1/logs.
func (s *Service) Logs(q api.LogQuery) api.LogList {
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	limit = min(limit, logMaxLines)
	lines, next := s.logs.query(q.Since, q.Level, q.Source, q.Q, limit)
	s.mu.Lock()
	level := s.logLevel()
	s.mu.Unlock()
	return api.LogList{Logs: lines, Next: next, Level: level}
}

// FollowLogs calls fn with each new batch of lines that pass q, starting
// after q.Since, until ctx ends or fn fails.
func (s *Service) FollowLogs(ctx context.Context, q api.LogQuery, fn func([]api.LogEntry) error) error {
	ch, stop := s.logs.subscribe()
	defer stop()
	since := q.Since
	for {
		lines, next := s.logs.query(since, q.Level, q.Source, q.Q, logMaxLines)
		since = next
		if len(lines) > 0 {
			if err := fn(lines); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ch:
		}
	}
}
