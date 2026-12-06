package singbox

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/core"
)

// TestEndToEndSmart: a smart group in the real core moves off a member
// that starts refusing connections, says why, and reports scores.
func TestEndToEndSmart(t *testing.T) {
	if os.Getenv("LINKER_SKIP_E2E") != "" {
		t.Skip("LINKER_SKIP_E2E set")
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/generate_204" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer backend.Close()
	portA, serverA := serverOnFreePort(t, "sm-secret")
	portB, serverB := serverOnFreePort(t, "sm-secret")
	mixed := freePort(t)
	// A long interval: after the first check, only real connections tell
	// the group that A stopped working.
	y := fmt.Sprintf(`
mode: rule
listen: 127.0.0.1:%d
dns: {remote: [], direct: [system]}
test_url: %s/generate_204
proxies:
  - {name: A, type: shadowsocks, server: 127.0.0.1, port: %d, method: aes-128-gcm, password: sm-secret}
  - {name: B, type: shadowsocks, server: 127.0.0.1, port: %d, method: aes-128-gcm, password: sm-secret}
groups:
  - {name: Smart, type: smart, proxies: [A, B], interval: 1h, timeout: 2000}
rules:
  - MATCH,Smart
`, mixed, backend.URL, portA, portB)
	cfg := compileProfile(t, y, compile.Options{})
	if !strings.Contains(string(cfg), `"type": "linker-smart"`) {
		t.Fatalf("not compiled as linker-smart:\n%s", cfg)
	}
	c := New()
	if err := c.Start(cfg); err != nil {
		t.Fatal(err)
	}
	defer c.Stop()
	pu, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", mixed))
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu), DisableKeepAlives: true}, Timeout: 3 * time.Second}
	state := func() core.GroupState {
		gs, err := c.Groups()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range gs {
			if g.Name == "Smart" {
				return g
			}
		}
		t.Fatal("group Smart missing")
		return core.GroupState{}
	}
	waitFor := func(what string, ok func(core.GroupState) bool) core.GroupState {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if resp, err := client.Get(backend.URL); err == nil {
				resp.Body.Close()
			}
			if g := state(); ok(g) {
				return g
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("%s: %+v", what, state())
		return core.GroupState{}
	}
	// Both tested and scored; the group is on the first member that tested
	// good (either may answer first), and says so.
	g := waitFor("both tested", func(g core.GroupState) bool {
		return (g.Now == "A" || g.Now == "B") && g.Scores["A"].Samples > 0 && g.Scores["B"].Samples > 0
	})
	cur, other := g.Now, map[string]string{"A": "B", "B": "A"}[g.Now]
	if g.Type != "smart" || g.LastSwitch == nil || g.LastSwitch.From != "" || g.LastSwitch.To != cur || g.Scores[cur].Score <= 0 || g.Scores[cur].SuccessRate != 1 || g.Scores[cur].Down {
		t.Fatalf("start: %+v (switch %+v)", g, g.LastSwitch)
	}

	// A starts refusing connections. Each request still gets through: the
	// destination leaves A at its first failure (and that connection
	// falls back to B at once). One destination failing does not take A
	// down for the whole group; a failed health check does, and the
	// switch says why, naming members only.
	_ = map[string]*Core{"A": serverA, "B": serverB}[cur].Stop()
	for range 5 {
		resp, err := client.Get(backend.URL)
		if err != nil {
			t.Fatalf("a request failed while B works: %v", err)
		}
		resp.Body.Close()
	}
	if a := state().Scores[cur]; a.Failures < 1 {
		t.Fatalf("%s's failure not counted: %+v", cur, a)
	}
	b, err := c.running()
	if err != nil {
		t.Fatal(err)
	}
	ob, _ := b.Outbound().Outbound("Smart")
	if _, err := ob.(*smart).URLTest(t.Context()); err != nil {
		t.Fatal(err)
	}
	g = waitFor("the check failed", func(g core.GroupState) bool { return g.Now == other })
	sw := g.LastSwitch
	if sw == nil || sw.From != cur || sw.To != other {
		t.Fatalf("switch: %+v", sw)
	}
	if !strings.Contains(sw.Reason, cur+" ") || strings.Contains(sw.Reason, "127.0.0.1") {
		t.Fatalf("reason: %q", sw.Reason)
	}
	if a := g.Scores[cur]; !a.Down {
		t.Fatalf("%s not down: %+v", cur, a)
	}
	// Traffic keeps flowing through B.
	resp, err := client.Get(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
