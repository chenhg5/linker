package sysproxy

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNetworkSetupHeld(t *testing.T) {
	const ours = "127.0.0.1:7890"
	all := Proxies{HTTP: ours, HTTPS: ours, SOCKS: ours}
	for _, c := range []struct {
		name   string
		eff    Proxies
		change map[string]string // "" turns the setting off
		want   Status
	}{
		{"untouched", all, nil, Status{Enabled: true, Server: ours}},
		{"another program, every service", Proxies{HTTP: "127.0.0.1:6152", HTTPS: "127.0.0.1:6152", SOCKS: "127.0.0.1:6153"},
			map[string]string{"Wi-Fi/webproxy": "127.0.0.1:6152", "USB LAN/webproxy": "127.0.0.1:6152"}, Status{Enabled: true, Server: "127.0.0.1:6152"}},
		{"only the service in use turned off", Proxies{},
			map[string]string{"Wi-Fi/webproxy": "", "Wi-Fi/securewebproxy": "", "Wi-Fi/socksfirewallproxy": ""}, Status{}},
		{"only HTTPS", Proxies{HTTP: ours, HTTPS: "proxy.corp:8080", SOCKS: ours},
			map[string]string{"Wi-Fi/securewebproxy": "proxy.corp:8080"}, Status{Enabled: true, Server: "proxy.corp:8080"}},
		{"a VPN's own proxy past the settings", Proxies{HTTP: "10.8.0.1:3128", HTTPS: "10.8.0.1:3128"}, nil, Status{Enabled: true, Server: ours}},
		{"no network", Proxies{}, nil, Status{Enabled: true, Server: ours}},
	} {
		f := &fakeMac{on: map[string]string{}}
		n := networkSetup{run: f.run}
		if err := n.enable("127.0.0.1", 7890); err != nil {
			t.Fatal(err)
		}
		maps.Copy(f.on, c.change)
		maps.DeleteFunc(f.on, func(_, v string) bool { return v == "" })
		for _, server := range []string{ours, "localhost:7890"} {
			want := c.want
			if want.Server == ours {
				want.Server = server
			}
			if got, err := n.held(server, c.eff); err != nil || got.Enabled != want.Enabled || got.Server != want.Server {
				t.Errorf("%s (%s): got %+v %v, want %+v", c.name, server, got, err, want)
			}
		}
	}
}

func TestFileStamp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings")
	missing := fileStamp(p)
	if missing == "" {
		t.Fatal("a missing file must not read as no stamp")
	}
	if err := os.WriteFile(p, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := fileStamp(p)
	if first == missing || fileStamp(p) != first {
		t.Fatalf("%q, then %q", missing, first)
	}
	if err := os.Chtimes(p, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if fileStamp(p) == first {
		t.Fatal("a written file keeps its stamp")
	}
}
