package integration

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

// TestFallbackGroupThroughCLI: a fallback group whose first member is down
// runs on the next one, and group list says which and why.
func TestFallbackGroupThroughCLI(t *testing.T) {
	h := newHarness(t)
	check := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer check.Close()
	// A port nothing listens on: the first member is down.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := l.Addr().(*net.TCPAddr).Port
	l.Close()
	prof := fmt.Sprintf(`mode: rule
listen: 127.0.0.1:%d
dns: {direct: [system]}
test_url: %s/generate_204
proxies:
  - {name: Dead, type: shadowsocks, server: 127.0.0.1, port: %d, method: aes-128-gcm, password: made-up}
groups:
  - {name: Backup, type: fallback, proxies: [Dead, DIRECT], interval: 1s, timeout: 1000}
rules:
  - MATCH,Backup
`, h.mixed, check.URL, dead)
	if err := os.WriteFile(filepath.Join(h.home, "profile.yaml"), []byte(prof), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ok(nil, "profile", "set", "--file", filepath.Join(h.home, "profile.yaml"))
	h.ok(nil, "core", "start")
	defer h.run("core", "stop")
	deadline := time.Now().Add(15 * time.Second)
	var last []core.GroupState
	for time.Now().Before(deadline) {
		var gs []core.GroupState
		h.ok(&gs, "group", "list")
		last = gs
		for _, g := range gs {
			if g.Name == "Backup" && g.Type == "fallback" && g.Now == "DIRECT" && strings.Contains(g.Unhealthy["Dead"], "health check failed") {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("group list: %+v", last)
}

// TestSmartGroupThroughCLI: a smart group leaves a member that does not
// work, and group list shows the scores and why it switched.
func TestSmartGroupThroughCLI(t *testing.T) {
	h := newHarness(t)
	check := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer check.Close()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := l.Addr().(*net.TCPAddr).Port
	l.Close()
	prof := fmt.Sprintf(`mode: rule
listen: 127.0.0.1:%d
dns: {direct: [system]}
test_url: %s/generate_204
proxies:
  - {name: Dead, type: shadowsocks, server: 127.0.0.1, port: %d, method: aes-128-gcm, password: made-up}
groups:
  - {name: Auto, type: smart, proxies: [Dead, DIRECT], interval: 1s, timeout: 1000}
rules:
  - MATCH,Auto
`, h.mixed, check.URL, dead)
	if err := os.WriteFile(filepath.Join(h.home, "profile.yaml"), []byte(prof), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ok(nil, "profile", "set", "--file", filepath.Join(h.home, "profile.yaml"))
	h.ok(nil, "core", "start")
	defer h.run("core", "stop")
	deadline := time.Now().Add(15 * time.Second)
	var last []core.GroupState
	for time.Now().Before(deadline) {
		var gs []core.GroupState
		h.ok(&gs, "group", "list")
		last = gs
		for _, g := range gs {
			sw := g.LastSwitch
			// The group never starts on Dead: it takes the first member
			// that tests good (a first choice, from nothing), and Dead is
			// down.
			if g.Name == "Auto" && g.Type == "smart" && g.Now == "DIRECT" && sw != nil && sw.From == "" && sw.To == "DIRECT" &&
				g.Scores["Dead"].Down && g.Scores["DIRECT"].Samples > 0 && !strings.Contains(sw.Reason, "127.0.0.1") {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("group list: %+v", last)
}
