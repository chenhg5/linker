package daemon

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core/singbox"
	"github.com/chenhg5/linker/internal/secretstore"
)

// The core's stats API port is picked free when Linker starts, but the core
// binds it only when it starts: another program may take it in between.
// The start then moves to a free port instead of failing with "address
// already in use" (seen in CI).
func TestCoreStartsWhenTheStatsPortIsTaken(t *testing.T) {
	home := t.TempDir()
	mixed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := mixed.Addr().String()
	mixed.Close()
	prof := fmt.Sprintf("mode: rule\nlisten: %s\ndns: {direct: [system]}\ngroups:\n  - {name: Proxy, type: select, proxies: [DIRECT]}\nrules:\n  - MATCH,Proxy\n", listen)
	if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(prof), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Home: home, Core: singbox.New(), SystemProxy: nopProxy{}, Secrets: secretstore.NewFileStore(filepath.Join(home, "secrets")), NoUpdates: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Shutdown)

	taken := s.ctrl
	other, err := net.Listen("tcp", taken) // another program takes it
	if err != nil {
		t.Fatalf("hold %s: %v", taken, err)
	}
	defer other.Close()

	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatalf("start with the stats port taken: %v", err)
	}
	if !s.core.Running() {
		t.Fatal("core not running")
	}
	if s.ctrl == taken || s.ctrl == "" {
		t.Fatalf("stats address still %s", s.ctrl)
	}
	// The core serves its stats on the new address, with the secret.
	req, _ := http.NewRequest("GET", "http://"+s.ctrl+"/version", nil)
	req.Header.Set("Authorization", "Bearer "+s.secret)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("stats API on %s: %v", s.ctrl, err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stats API on %s: %s", s.ctrl, resp.Status)
	}
	found := false
	for _, e := range s.Events(0).Events {
		if strings.Contains(e.Text, "the stats port "+taken+" was taken by another program; using "+s.ctrl) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no event about the move: %+v", s.Events(0).Events)
	}

	// Later builds use the new address: a restart works with the old port
	// still held.
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatalf("restart: %v", err)
	}
}
