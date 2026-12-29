package linkerkit

import (
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/daemon"
)

// movingHost is a phone that changes networks.
type movingHost struct {
	fakeHost
	netMu sync.Mutex
	net   string
}

func (h *movingHost) NetworkJSON() string {
	h.netMu.Lock()
	defer h.netMu.Unlock()
	return h.net
}

func (h *movingHost) join(m *Manager, network string) {
	h.netMu.Lock()
	h.net = network
	h.netMu.Unlock()
	m.NetworkChanged()
}

// TestPhoneRangePolicy: on Android, a policy for an address range applies on
// the networks in it, and leaving them brings back the person's own mode.
func TestPhoneRangePolicy(t *testing.T) {
	dir := t.TempDir()
	host := &movingHost{fakeHost: fakeHost{t: t, dir: dir}, net: `{"interface":"rmnet0","type":"other","addrs":["10.33.2.9/30"],"gateway":"10.33.2.10"}`}
	m, err := newManager(dir, host, daemon.PlatformAndroid)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	// What the app sends (LinkerApi.addNetPolicy).
	call(t, m, "POST", "/v1/network/policies", map[string]any{"policy": map[string]any{
		"name": "Home", "match": map[string]any{"cidr": []string{"192.168.31.0/24"}}, "mode": "direct",
	}})
	wait := func(policy, mode string) {
		t.Helper()
		var gotPolicy, gotMode any
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			gotPolicy, gotMode = call(t, m, "GET", "/v1/network", nil)["policy"], call(t, m, "GET", "/v1/status", nil)["mode"]
			if s, _ := gotPolicy.(string); s == policy && gotMode == mode {
				return
			}
		}
		t.Fatalf("policy %v, mode %v; want %q, %q", gotPolicy, gotMode, policy, mode)
	}
	wait("", "rule")
	host.join(m, `{"interface":"wlan0","type":"wifi","addrs":["192.168.31.77/24"],"gateway":"192.168.31.1"}`)
	wait("Home", "direct")
	host.join(m, `{"interface":"wlan0","type":"wifi","addrs":["192.168.5.20/24"],"gateway":"192.168.5.1"}`)
	wait("", "rule")
}
