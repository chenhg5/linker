package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/unlock"
	ut "github.com/chenhg5/linker/internal/unlock/unlocktest"
)

// unlockCore is a core whose lines answer service checks offline.
type unlockCore struct {
	nopCore
	on *bool
	p  *ut.Prober
}

func (c unlockCore) Running() bool                    { return *c.on }
func (unlockCore) Groups() ([]core.GroupState, error) { return nil, nil }
func (c unlockCore) Probe(ctx context.Context, line string, req core.ProbeRequest) (core.ProbeResponse, error) {
	return c.p.Probe(ctx, line, req)
}

// unlockProfile has the named lines (socks nodes), a group Proxy of a and
// b plus the nested group Inner (c and DIRECT).
func unlockProfile(t *testing.T, names ...string) *profile.Profile {
	t.Helper()
	var b strings.Builder
	b.WriteString("mode: rule\nlisten: 127.0.0.1:27993\nproxies:\n")
	for i, n := range names {
		fmt.Fprintf(&b, "  - {name: %q, type: socks, server: 10.0.%d.%d, port: 1080}\n", n, i/200, i%200+1)
	}
	if slices.Contains(names, "a") && slices.Contains(names, "b") && slices.Contains(names, "c") {
		b.WriteString("groups:\n  - {name: Proxy, type: select, proxies: [a, b, Inner]}\n  - {name: Inner, type: select, proxies: [c, DIRECT]}\n")
	}
	b.WriteString("rules:\n  - MATCH,DIRECT\n")
	p, err := profile.Parse([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// testClock moves when the test says, or when the engine waits.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type unlockEnv struct {
	s     *Service
	p     *ut.Prober
	on    *bool
	clock *testClock
	home  string
	lines map[string]ut.Routes
}

func newUnlockService(t *testing.T, home string, lines map[string]ut.Routes, cfg Config) *unlockEnv {
	t.Helper()
	on := true
	p := ut.New(t, lines)
	cfg.Home, cfg.Core, cfg.SystemProxy = home, unlockCore{on: &on, p: p}, nopProxy{}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range lines {
		names = append(names, n)
	}
	slices.Sort(names)
	s.mu.Lock()
	s.prof = unlockProfile(t, names...)
	s.mu.Unlock()
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	s.clock = clock.Now
	s.unlock.engine.Sleep = func(context.Context, time.Duration) error { return nil } // no waiting between requests
	return &unlockEnv{s: s, p: p, on: &on, clock: clock, home: home, lines: lines}
}

func (e *unlockEnv) check(t *testing.T, req api.UnlockCheckRequest) api.UnlockCheck {
	t.Helper()
	out, err := e.s.CheckUnlock(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func code(err error) string {
	var ae *api.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func abc() map[string]ut.Routes {
	return map[string]ut.Routes{
		"a": ut.Everything("JP", "JPN"),
		"b": ut.Merge(ut.NetflixOriginals("HK"), ut.DisneyUnavailable(), ut.YouTubeBlocked("HK"), ut.ChatGPTBlocked("HK"), ut.ClaudeUnavailable("HK"), ut.GeminiPage("HKG")),
		"c": ut.Everything("US", "USA"),
	}
}

// A check asks each service through each line once; results are kept in
// unlock.json (0600), reused for 6 hours, and force asks again except
// what was asked in the last 10 minutes.
func TestUnlockCheckAndReuse(t *testing.T) {
	e := newUnlockService(t, t.TempDir(), abc(), Config{})
	out := e.check(t, api.UnlockCheckRequest{Nodes: []string{"a", "b"}})
	if out.Checked != 12 || len(out.Skipped) != 0 || len(out.RateLimited) != 0 {
		t.Fatalf("checked %d, skipped %v, limited %v", out.Checked, out.Skipped, out.RateLimited)
	}
	if r := out.Results["a"]["netflix"]; r.Status != "available" || r.Region != "JP" {
		t.Fatalf("a netflix: %+v", r)
	}
	if r := out.Results["b"]["netflix"]; r.Status != "partial" || r.Region != "HK" {
		t.Fatalf("b netflix: %+v", r)
	}
	if r := out.Results["b"]["chatgpt"]; r.Status != "blocked" || !r.CheckedAt.Equal(e.clock.Now()) {
		t.Fatalf("b chatgpt: %+v", r)
	}
	if _, ok := out.Results["c"]; ok {
		t.Fatal("a line not asked for came back")
	}
	path := filepath.Join(e.home, "unlock.json")
	if fi, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("unlock.json: %v %v", fi, err)
	}
	calls := e.p.Calls("")

	again := e.check(t, api.UnlockCheckRequest{Nodes: []string{"a", "b"}})
	if again.Checked != 0 || len(again.Skipped["a"]) != 6 || e.p.Calls("") != calls || again.Results["a"]["netflix"].Region != "JP" {
		t.Fatalf("not reused: %+v, %d calls", again, e.p.Calls("")-calls)
	}
	e.clock.Add(5 * time.Minute)
	if f := e.check(t, api.UnlockCheckRequest{Nodes: []string{"a"}, Force: true}); f.Checked != 0 {
		t.Fatalf("force within 10 minutes asked %d", f.Checked)
	}
	e.clock.Add(10 * time.Minute)
	if f := e.check(t, api.UnlockCheckRequest{Nodes: []string{"a"}, Targets: []string{"chatgpt", "chatgpt"}, Force: true}); f.Checked != 1 || len(f.Results["a"]) != 1 {
		t.Fatalf("force after 10 minutes: %+v", f)
	}
	if f := e.check(t, api.UnlockCheckRequest{Nodes: []string{"a"}}); f.Checked != 0 {
		t.Fatalf("within 6 hours asked %d", f.Checked)
	}
	e.clock.Add(6 * time.Hour)
	if f := e.check(t, api.UnlockCheckRequest{Nodes: []string{"a"}}); f.Checked != 6 {
		t.Fatalf("after 6 hours asked %d", f.Checked)
	}

	// GET /v1/unlock reads the cache; it survives a restart, and lines
	// that are gone are dropped when it is next written.
	rec := httptest.NewRecorder()
	InProcessHandler(e.s).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/unlock", nil))
	var st api.UnlockState
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 || len(st.Targets) != 6 || st.List.Source != "builtin" || st.Results["b"]["claude"].Status != "blocked" {
		t.Fatalf("GET /v1/unlock: %d %s", rec.Code, rec.Body)
	}
	e2 := newUnlockService(t, e.home, map[string]ut.Routes{"a": abc()["a"], "c": abc()["c"]}, Config{})
	if st, _ := e2.s.Unlock(); st.Results["b"]["netflix"].Status != "partial" {
		t.Fatalf("after a restart: %+v", st.Results)
	}
	e2.check(t, api.UnlockCheckRequest{Nodes: []string{"c"}, Targets: []string{"netflix"}})
	if st, _ := e2.s.Unlock(); st.Results["b"] != nil || st.Results["a"] == nil || st.Results["c"]["netflix"].Region != "US" {
		t.Fatalf("pruning: %+v", st.Results)
	}
}

// Which lines: a group's members (nested groups followed, DIRECT left
// out), named lines, or all; mistakes are named.
func TestUnlockLines(t *testing.T) {
	e := newUnlockService(t, t.TempDir(), abc(), Config{})
	out := e.check(t, api.UnlockCheckRequest{Group: "Proxy", Targets: []string{"chatgpt"}})
	var got []string
	for l := range out.Results {
		got = append(got, l)
	}
	slices.Sort(got)
	if strings.Join(got, ",") != "a,b,c" || out.Checked != 3 {
		t.Fatalf("group lines %v, checked %d", got, out.Checked)
	}
	for _, c := range []struct {
		req  api.UnlockCheckRequest
		code string
	}{
		{api.UnlockCheckRequest{Nodes: []string{"nope"}}, api.CodeNotFound},
		{api.UnlockCheckRequest{Group: "Nope"}, api.CodeNotFound},
		{api.UnlockCheckRequest{Targets: []string{"hulu"}}, api.CodeNotFound},
		{api.UnlockCheckRequest{Nodes: []string{"a"}, Group: "Proxy"}, api.CodeBadRequest},
	} {
		if _, err := e.s.CheckUnlock(context.Background(), c.req); code(err) != c.code {
			t.Errorf("%+v: %v, want %s", c.req, err, c.code)
		}
	}
}

// At most 100 lines per run, refused before anything is asked.
func TestUnlockAtMost100Lines(t *testing.T) {
	lines := map[string]ut.Routes{}
	for i := range 101 {
		lines[fmt.Sprintf("n%03d", i)] = nil
	}
	e := newUnlockService(t, t.TempDir(), lines, Config{})
	_, err := e.s.CheckUnlock(context.Background(), api.UnlockCheckRequest{})
	var ae *api.Error
	if !errors.As(err, &ae) || ae.Code != api.CodeInvalid || ae.Retryable || e.p.Calls("") != 0 {
		t.Fatalf("101 lines: %v (%d calls)", err, e.p.Calls(""))
	}
	if out := e.check(t, api.UnlockCheckRequest{Nodes: []string{"n000", "n001"}, Targets: []string{"chatgpt"}}); out.Results["n000"]["chatgpt"].Error != api.UnlockFailed {
		t.Fatalf("a line that fails: %+v", out.Results)
	}
}

// A service that answers 429 is not asked again in the run.
func TestUnlockRateLimited(t *testing.T) {
	lines := map[string]ut.Routes{}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		lines[n] = ut.Merge(ut.RateLimited("api.openai.com"), ut.ClaudeAvailable("US"))
	}
	e := newUnlockService(t, t.TempDir(), lines, Config{})
	out := e.check(t, api.UnlockCheckRequest{Targets: []string{"chatgpt", "claude"}})
	if !slices.Equal(out.RateLimited, []string{"chatgpt"}) || e.p.Calls("api.openai.com") > unlock.DefaultPerTarget {
		t.Fatalf("limited %v after %d requests", out.RateLimited, e.p.Calls("api.openai.com"))
	}
	for l, m := range out.Results {
		if m["chatgpt"].Error != api.UnlockRateLimited || m["claude"].Status != "available" {
			t.Fatalf("%s: %+v", l, m)
		}
	}
	// Asked again only after the 10-minute floor.
	if again := e.check(t, api.UnlockCheckRequest{Targets: []string{"chatgpt"}}); again.Checked != 0 {
		t.Fatalf("asked a rate-limited service again at once: %d", again.Checked)
	}
	e.clock.Add(11 * time.Minute)
	if again := e.check(t, api.UnlockCheckRequest{Targets: []string{"chatgpt"}}); again.Checked != 5 {
		t.Fatalf("after the floor: %d", again.Checked)
	}
}

// Linker off: turn it on first. One check at a time. Spacing comes from
// the engine's clock.
func TestUnlockNeedsLinkerOnAndRunsOneAtATime(t *testing.T) {
	e := newUnlockService(t, t.TempDir(), abc(), Config{})
	*e.on = false
	if _, err := e.s.CheckUnlock(context.Background(), api.UnlockCheckRequest{}); code(err) != api.CodeUnavailable {
		t.Fatalf("off: %v", err)
	}
	*e.on = true
	e.s.unlock.running.Lock()
	_, err := e.s.CheckUnlock(context.Background(), api.UnlockCheckRequest{})
	e.s.unlock.running.Unlock()
	var ae *api.Error
	if !errors.As(err, &ae) || ae.Code != api.CodeUnavailable || !ae.Retryable {
		t.Fatalf("second run: %v", err)
	}
	var mu sync.Mutex
	var waits []time.Duration
	e.s.unlock.engine.Sleep = func(_ context.Context, d time.Duration) error {
		mu.Lock()
		waits = append(waits, d)
		mu.Unlock()
		e.clock.Add(d)
		return nil
	}
	e.s.unlock.engine.PerTarget = 1
	e.check(t, api.UnlockCheckRequest{Targets: []string{"chatgpt"}})
	if len(waits) < 2 || slices.Min(waits) < unlock.DefaultMinGap || slices.Max(waits) > unlock.DefaultMaxGap {
		t.Fatalf("waits %v", waits)
	}
}

// Inside the phone apps the checks are not offered: features.unlock is
// false and the endpoints answer unsupported. Desktops offer them.
func TestUnlockUnsupportedOnPhones(t *testing.T) {
	desk := newUnlockService(t, t.TempDir(), abc(), Config{})
	if !desk.s.Status().Features.Unlock || desk.s.Diagnostics().Unlock == nil {
		t.Fatal("a desktop does not offer service checks")
	}
	for _, platform := range []string{PlatformIOS, PlatformAndroid} {
		e := newUnlockService(t, t.TempDir(), abc(), Config{Platform: platform})
		st := e.s.Status()
		if st.Features.Unlock {
			t.Fatalf("%s: features.unlock", platform)
		}
		if _, err := e.s.CheckUnlock(context.Background(), api.UnlockCheckRequest{}); code(err) != api.CodeUnsupported {
			t.Fatalf("%s check: %v", platform, err)
		}
		if _, err := e.s.Unlock(); code(err) != api.CodeUnsupported {
			t.Fatalf("%s get: %v", platform, err)
		}
		if _, err := e.s.UpdateUnlockList(context.Background(), api.UnlockUpdateRequest{}); code(err) != api.CodeUnsupported {
			t.Fatalf("%s update: %v", platform, err)
		}
		if e.s.Diagnostics().Unlock != nil || e.p.Calls("") != 0 {
			t.Fatalf("%s: diagnostics or requests", platform)
		}
	}
}

// The diagnostics report counts the checks and gives the time of the
// latest one: never a line, a region or a per-line result.
func TestUnlockInDiagnostics(t *testing.T) {
	lines := abc()
	lines["Tokyo Premium 7"] = ut.RateLimited("api.openai.com")
	e := newUnlockService(t, t.TempDir(), lines, Config{})
	e.check(t, api.UnlockCheckRequest{Nodes: []string{"a", "b"}, Targets: []string{"netflix", "chatgpt"}})
	e.check(t, api.UnlockCheckRequest{Nodes: []string{"Tokyo Premium 7"}, Targets: []string{"netflix", "chatgpt"}}) // its own run: the 429 stops chatgpt for this run only
	d := e.s.Diagnostics().Unlock
	want := api.DiagUnlock{List: "builtin", Services: 6, Lines: 3, Results: 6, RateLimited: 1, Errors: 1, LastCheck: e.clock.Now()}
	if d == nil || *d != want {
		t.Fatalf("got %+v, want %+v", d, want)
	}
	b, _ := json.Marshal(d)
	for _, leak := range []string{"Tokyo", `"a"`, "JP", "HK", "netflix", "available", "partial"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("diagnostics carry %q: %s", leak, b)
		}
	}
}

// An update downloads a list (https), checks it with the same limits as
// the built-in one and switches; a refused list keeps the one in use.
func TestUnlockUpdateList(t *testing.T) {
	good := strings.Replace(string(unlock.BuiltinYAML()), "  - id: gemini\n", "  - id: gemini-x\n", 1)
	bodies := map[string]string{
		"/good.yaml":  good,
		"/bad.yaml":   good + "    cookie: yes\n",
		"/http.yaml":  strings.Replace(good, "https://chatgpt.com/cdn-cgi/trace", "http://chatgpt.com/cdn-cgi/trace", 1),
		"/huge.yaml":  good + "#" + strings.Repeat("x", unlock.MaxListBytes),
		"/v2.yaml":    strings.Replace(good, "version: 1", "version: 2", 1),
		"/token.yaml": good,
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := bodies[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(b))
	}))
	defer srv.Close()
	home := t.TempDir()
	e := newUnlockService(t, home, abc(), Config{HTTPClient: srv.Client()})
	*e.on = false // the download goes direct; nothing to retry through
	ctx := context.Background()

	dry, err := e.s.UpdateUnlockList(ctx, api.UnlockUpdateRequest{URL: srv.URL + "/good.yaml", DryRun: true})
	if err != nil || !dry.DryRun || !dry.Changed || len(dry.Targets) != 6 || dry.Targets[5].ID != "gemini-x" {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
	if st, _ := e.s.Unlock(); st.List.Source != "builtin" || st.Targets[5].ID != "gemini" {
		t.Fatal("a dry run switched lists")
	}
	if _, err := os.Stat(filepath.Join(home, "unlock-targets.yaml")); err == nil {
		t.Fatal("a dry run wrote the list")
	}
	up, err := e.s.UpdateUnlockList(ctx, api.UnlockUpdateRequest{URL: srv.URL + "/good.yaml"})
	if err != nil || up.DryRun || !up.Changed {
		t.Fatalf("update: %+v %v", up, err)
	}
	st, _ := e.s.Unlock()
	if st.Targets[5].ID != "gemini-x" || st.List.Source != srv.URL+"/…" || !st.List.Updated.Equal(e.clock.Now()) {
		t.Fatalf("after update: %+v", st.List)
	}
	if fi, err := os.Stat(filepath.Join(home, "unlock-targets.yaml")); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("unlock-targets.yaml: %v %v", fi, err)
	}
	if again, err := e.s.UpdateUnlockList(ctx, api.UnlockUpdateRequest{}); err != nil || again.Changed {
		t.Fatalf("an update from the same address: %+v %v", again, err)
	}

	for _, c := range []struct{ path, code string }{
		{"/bad.yaml", api.CodeInvalid}, {"/http.yaml", api.CodeInvalid}, {"/huge.yaml", api.CodeInvalid},
		{"/v2.yaml", api.CodeInvalid}, {"/missing.yaml", api.CodeUnavailable},
	} {
		_, err := e.s.UpdateUnlockList(ctx, api.UnlockUpdateRequest{URL: srv.URL + c.path})
		if code(err) != c.code {
			t.Errorf("%s: %v, want %s", c.path, err, c.code)
		}
		if err != nil && strings.Contains(err.Error(), srv.URL) {
			t.Errorf("%s: the error repeats the address: %v", c.path, err)
		}
		if st, _ := e.s.Unlock(); st.Targets[5].ID != "gemini-x" {
			t.Fatalf("%s: a refused list replaced the one in use", c.path)
		}
	}
	if _, err := e.s.UpdateUnlockList(ctx, api.UnlockUpdateRequest{URL: "http://example.org/t.yaml"}); code(err) != api.CodeBadRequest {
		t.Fatalf("http address: %v", err)
	}

	// The downloaded list survives a restart; a damaged copy falls back
	// to the built-in list.
	e2 := newUnlockService(t, home, abc(), Config{})
	if st, _ := e2.s.Unlock(); st.Targets[5].ID != "gemini-x" || st.List.Source == "builtin" {
		t.Fatalf("after a restart: %+v", st.List)
	}
	if err := os.WriteFile(filepath.Join(home, "unlock-targets.yaml"), []byte("version: 1\ntargets: [oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	e3 := newUnlockService(t, home, abc(), Config{})
	if st, _ := e3.s.Unlock(); st.Targets[5].ID != "gemini" || st.List.Source != "builtin" {
		t.Fatalf("a damaged list: %+v", st.List)
	}
}
