package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/ruleset"
)

// loadCore counts the configs the daemon loads (Start), keeping the last.
type loadCore struct {
	fakeCore
	mu    *sync.Mutex
	loads *int
	last  *[]byte
}

func (c loadCore) Start(cfg []byte) error {
	c.mu.Lock()
	*c.loads++
	*c.last = append([]byte(nil), cfg...)
	c.mu.Unlock()
	return c.fakeCore.Start(cfg)
}

// toServer sends every request, whatever its host, to srv: the GitHub
// addresses of the geo data are answered locally, nothing goes out.
type toServer struct{ srv *httptest.Server }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(t.srv.URL)
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host, r2.Host = u.Scheme, u.Host, r.URL.Host
	return http.DefaultTransport.RoundTrip(r2)
}

func TestRuleSetsGeoAndLists(t *testing.T) {
	// A stand-in for the core's .srs reader: data that says BROKEN is not a
	// rule set (the real check is in internal/core/singbox).
	old := ruleset.CheckBinary
	t.Cleanup(func() { ruleset.CheckBinary = old })
	ruleset.CheckBinary = func(b []byte) error {
		if bytes.Contains(b, []byte("BROKEN")) {
			return errors.New("bad rule set")
		}
		return nil
	}
	var mu sync.Mutex
	files := map[string][]byte{
		"/SagerNet/sing-geoip/rule-set/geoip-cn.srs": []byte("SRS geoip-cn v1"),
		"/sub/SECRETTOKEN123/ads.list":               []byte("DOMAIN-SUFFIX,ads.example\n"),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		b, ok := files[r.URL.Path]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	serve := func(p string, b []byte) { mu.Lock(); files[p] = b; mu.Unlock() }

	home := t.TempDir()
	listURL := "https://lists.example/sub/SECRETTOKEN123/ads.list?key=abcdef123456"
	prof := "mode: rule\nlisten: 127.0.0.1:27996\ndns: {direct: [system], remote: []}\n" +
		"rule_sets:\n  - {name: Ads, url: \"" + listURL + "\", format: list}\n" +
		"rules:\n  - RULE-SET,Ads,REJECT\n  - GEOIP,CN,DIRECT\n  - MATCH,DIRECT\n"
	if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(prof), 0o600); err != nil {
		t.Fatal(err)
	}
	var on bool
	var loads int
	var last []byte
	var cmu sync.Mutex
	s, err := New(Config{Home: home, Core: loadCore{fakeCore{on: &on}, &cmu, &loads, &last}, SystemProxy: nopProxy{},
		HTTPClient: &http.Client{Transport: toServer{srv}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	count := func() int { cmu.Lock(); defer cmu.Unlock(); return loads }
	cfg := func() string { cmu.Lock(); defer cmu.Unlock(); return string(last) }
	find := func(name string) api.RuleSetInfo {
		for _, r := range s.RuleSets().RuleSets {
			if r.Name == name {
				return r
			}
		}
		t.Fatalf("no rule set %s in %+v", name, s.RuleSets().RuleSets)
		return api.RuleSetInfo{}
	}

	// Before any download: the list waits, the core downloads the geo data.
	if r := find("Ads"); r.Kind != "list" || r.Loaded != "waiting" || r.Source != "https://lists.example/***/ads.list?***" {
		t.Fatalf("list before: %+v", r)
	}
	if r := find("geoip-cn"); r.Kind != "geoip" || r.Loaded != "core" || r.Interval != "72h" {
		t.Fatalf("geo before: %+v", r)
	}
	if !strings.Contains(cfg(), `"type": "remote"`) || !strings.Contains(cfg(), "geoip-cn.srs") {
		t.Fatalf("geo should start as remote:\n%s", cfg())
	}

	// Background update while the list is unreachable: only the geo data
	// comes, and its first copy waits for the next reload.
	mu.Lock()
	listBody := files["/sub/SECRETTOKEN123/ads.list"]
	delete(files, "/sub/SECRETTOKEN123/ads.list")
	mu.Unlock()
	n := count()
	if _, err := s.updateRuleSets(ctx, nil, false, false); err != nil {
		t.Fatal(err)
	}
	if count() != n {
		t.Fatalf("background update reloaded the core %d times for a geo copy", count()-n)
	}
	if r := find("geoip-cn"); r.Loaded != "core" || r.UpdatedAt.IsZero() || r.Bytes == 0 {
		t.Fatalf("geo after background update: %+v", r)
	}
	if r := find("Ads"); r.Loaded != "waiting" || r.Error == "" {
		t.Fatalf("unreachable list: %+v", r)
	}

	// Asked for, a first copy in use: dry run says it reloads, then it does.
	geoPath := ruleListFile(s.ruleListBase("__linker_geo_geoip-cn"), "binary")
	quoted, _ := json.Marshal(geoPath) // as the config writes it (Windows: \\)
	inConfig := `"path": ` + string(quoted)
	before, _ := os.ReadFile(geoPath)
	serve("/SagerNet/sing-geoip/rule-set/geoip-cn.srs", []byte("SRS geoip-cn v2"))
	dry, err := s.UpdateRuleSets(ctx, api.RuleSetUpdate{Names: []string{"GEOIP-CN"}, DryRun: true})
	if err != nil || dry.Reload != "would_reload" || !strings.Contains(dry.ReloadReason, "geoip-cn") {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
	if now, _ := os.ReadFile(geoPath); !bytes.Equal(now, before) {
		t.Fatal("the dry run changed the copy")
	}
	n = count()
	res, err := s.UpdateRuleSets(ctx, api.RuleSetUpdate{Names: []string{"geoip-cn"}})
	if err != nil || res.Reload != "reloaded" || len(res.Results) != 1 || !res.Results[0].Changed || count() != n+1 {
		t.Fatalf("first copy: %+v %v (%d loads)", res, err, count()-n)
	}
	if !strings.Contains(cfg(), inConfig) || find("geoip-cn").Loaded != "local" {
		t.Fatalf("geo copy not loaded:\n%s", cfg())
	}

	// The list back: its first copy reloads the core in the background
	// too (it matched nothing before).
	serve("/sub/SECRETTOKEN123/ads.list", listBody)
	n = count()
	if _, err := s.updateRuleSets(ctx, []string{"Ads"}, false, false); err != nil {
		t.Fatal(err)
	}
	if r := find("Ads"); r.Loaded != "local" || r.Rules != 1 || r.Error != "" || count() != n+1 {
		t.Fatalf("list's first copy: %+v (%d loads)", r, count()-n)
	}

	// Changed contents: replaced in place, no reload.
	serve("/SagerNet/sing-geoip/rule-set/geoip-cn.srs", []byte("SRS geoip-cn v3"))
	n = count()
	res, err = s.UpdateRuleSets(ctx, api.RuleSetUpdate{})
	if err != nil || res.Reload != "none" || count() != n {
		t.Fatalf("content update: %+v %v (%d loads)", res, err, count()-n)
	}
	if b, _ := os.ReadFile(geoPath); string(b) != "SRS geoip-cn v3" {
		t.Fatalf("copy = %q", b)
	}

	// A damaged download, an HTML page, one too large: refused, the copy
	// and its update time kept, the error recorded; still loaded locally.
	good := find("geoip-cn")
	for _, bad := range [][]byte{[]byte("SRS BROKEN"), []byte("<html>oops</html>"), bytes.Repeat([]byte("x"), maxRuleSetBytes)} {
		serve("/SagerNet/sing-geoip/rule-set/geoip-cn.srs", bad)
		res, err = s.UpdateRuleSets(ctx, api.RuleSetUpdate{Names: []string{"geoip-cn"}})
		if err != nil || res.Results[0].Error == "" || res.Reload != "none" {
			t.Fatalf("bad download (%.20q): %+v %v", bad, res, err)
		}
		if b, _ := os.ReadFile(geoPath); string(b) != "SRS geoip-cn v3" {
			t.Fatalf("a bad download replaced the copy: %.20q", b)
		}
		r := find("geoip-cn")
		if r.Error == "" || !r.UpdatedAt.Equal(good.UpdatedAt) || r.Loaded != "local" {
			t.Fatalf("after a bad download: %+v", r)
		}
	}
	// A rebuild keeps the copy even though its last update failed.
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg(), inConfig) {
		t.Fatal("a failed update made the config fall back to the core's download")
	}

	// The list's token appears nowhere: API, errors, events.
	mu.Lock()
	delete(files, "/sub/SECRETTOKEN123/ads.list")
	mu.Unlock()
	res, _ = s.UpdateRuleSets(ctx, api.RuleSetUpdate{Names: []string{"Ads"}})
	if res.Results[0].Error == "" {
		t.Fatal("a missing list did not fail")
	}
	var seen []string
	for _, r := range s.RuleSets().RuleSets {
		seen = append(seen, r.Source, r.Error)
	}
	for _, it := range res.Results {
		seen = append(seen, it.Error)
	}
	for _, e := range s.Events(0).Events {
		seen = append(seen, e.Text)
	}
	if all := strings.Join(seen, "\n"); strings.Contains(all, "SECRETTOKEN123") || strings.Contains(all, "abcdef123456") {
		t.Fatalf("a token leaked:\n%s", all)
	}

	// Unknown names are refused.
	if _, err := s.UpdateRuleSets(ctx, api.RuleSetUpdate{Names: []string{"nope"}}); err == nil {
		t.Fatal("an unknown rule set was accepted")
	}
}

func TestSourceURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-cn.srs": "https://raw.githubusercontent.com/***/geoip-cn.srs",
		"https://example.com/rules.list":                                              "https://example.com/rules.list",
		"https://example.com/SECRETTOKEN":                                             "https://example.com/***",
		"https://user:pass@example.com:8443/a/b/c.yaml?token=x":                       "https://example.com:8443/***/c.yaml?***",
		"https://example.com":                                                         "https://example.com",
		"not a url":                                                                   "***",
	} {
		if got := sourceURL(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
