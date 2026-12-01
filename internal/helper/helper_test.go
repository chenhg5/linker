package helper

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/remote"
)

func sanitize(t *testing.T, cfg, home, dir string) (map[string]any, error) {
	t.Helper()
	b, err := Sanitize([]byte(cfg), home, dir)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m, nil
}

func TestSanitize(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	inside := filepath.Join(home, "rulesets", "a.json")
	if err := os.MkdirAll(filepath.Dir(inside), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := sanitize(t, `{
		"log": {"level": "info", "output": "/etc/cron.d/x"},
		"experimental": {
			"cache_file": {"enabled": true, "path": "/etc/passwd"},
			"clash_api": {"external_controller": "127.0.0.1:9090", "external_ui": "/tmp/ui", "secret": "s"},
			"v2ray_api": {"listen": "0.0.0.0:1"}
		},
		"route": {"rule_set": [{"type": "local", "tag": "a", "format": "source", "path": "`+inside+`"}]}
	}`, home, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m["log"].(map[string]any)["output"]; ok {
		t.Fatal("log output kept")
	}
	exp := m["experimental"].(map[string]any)
	if p := exp["cache_file"].(map[string]any)["path"]; p != filepath.Join(dir, "cache.db") {
		t.Fatalf("cache path %v", p)
	}
	api := exp["clash_api"].(map[string]any)
	if _, ok := api["external_ui"]; ok || api["secret"] != "s" {
		t.Fatalf("clash api %v", api)
	}
	if _, ok := exp["v2ray_api"]; ok {
		t.Fatal("v2ray_api kept")
	}
	if _, ok := exp["cache_file"].(map[string]any)["store_fakeip"]; ok {
		t.Fatal("store_fakeip added when the config did not ask")
	}
	m2, err := sanitize(t, `{"experimental": {"cache_file": {"enabled": true, "path": "/etc/x", "store_fakeip": true}}}`, home, dir)
	if err != nil {
		t.Fatal(err)
	}
	if cf := m2["experimental"].(map[string]any)["cache_file"].(map[string]any); cf["store_fakeip"] != true || cf["path"] != filepath.Join(dir, "cache.db") {
		t.Fatalf("store_fakeip should be kept, path forced: %v", cf)
	}

	bad := map[string]string{
		"rule set outside home":   `{"route": {"rule_set": [{"type": "local", "tag": "x", "path": "/etc/shadow"}]}}`,
		"relative rule set":       `{"route": {"rule_set": [{"type": "local", "tag": "x", "path": "a.json"}]}}`,
		"escape with ..":          `{"route": {"rule_set": [{"type": "local", "tag": "x", "path": "` + home + `/../../etc/shadow"}]}}`,
		"certificate outside":     `{"outbounds": [{"type": "trojan", "tls": {"certificate_path": "/root/.ssh/id_rsa"}}]}`,
		"controller on all hosts": `{"experimental": {"clash_api": {"external_controller": "0.0.0.0:9090"}}}`,
		"not json":                `{`,
	}
	for name, cfg := range bad {
		if _, err := sanitize(t, cfg, home, dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A symlink inside home that points outside it does not get through.
	link := filepath.Join(home, "link.json")
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, err := sanitize(t, `{"route": {"rule_set": [{"type": "local", "tag": "x", "path": "`+link+`"}]}}`, home, dir); err == nil {
		t.Error("symlink out of home accepted")
	}
	// Rules that match an app by its path read nothing.
	if _, err := sanitize(t, `{"route": {"rules": [{"process_path": ["/Applications/Linker.app/Contents/MacOS/linker-app"], "outbound": "direct"}]}}`, home, dir); err != nil {
		t.Errorf("process_path refused: %v", err)
	}
	// Transport paths ("path" without _path) are URL paths, not files.
	if _, err := sanitize(t, `{"outbounds": [{"type": "vless", "transport": {"type": "ws", "path": "/ws"}}]}`, home, dir); err != nil {
		t.Errorf("ws path refused: %v", err)
	}
}

type fakeCore struct{ started []byte }

func (f *fakeCore) Name() string                       { return "fake" }
func (f *fakeCore) Version() string                    { return "1" }
func (f *fakeCore) Check([]byte) error                 { return nil }
func (f *fakeCore) Start(c []byte) error               { f.started = c; return nil }
func (f *fakeCore) Stop() error                        { return nil }
func (f *fakeCore) Running() bool                      { return f.started != nil }
func (f *fakeCore) Groups() ([]core.GroupState, error) { return nil, nil }
func (f *fakeCore) Select(string, string) error        { return nil }
func (f *fakeCore) Test(context.Context, []string, string, time.Duration) ([]core.Delay, error) {
	return nil, nil
}

func serve(t *testing.T, owner int) (string, *fakeCore) {
	t.Helper()
	dir := t.TempDir()
	sock := filepath.Join(dir, "h.sock")
	fc := &fakeCore{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{Socket: sock, Dir: filepath.Join(dir, "d"), OwnerUID: owner, OwnerHome: dir, Core: fc, flush: func() {}})
	}()
	t.Cleanup(func() { cancel(); <-done })
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return sock, fc
}

func TestServeFiltersConfigs(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Unix sockets with peer credentials")
	}
	sock, fc := serve(t, os.Getuid())
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v %v", fi.Mode(), err)
	}
	c := remote.Dial(sock)
	if err := c.Start([]byte(`{"log": {"output": "/etc/x"}}`)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(fc.started), "/etc/x") || !strings.Contains(string(fc.started), "cache.db") {
		t.Fatalf("core got %s", fc.started)
	}
	if err := c.Start([]byte(`{"route": {"rule_set": [{"type": "local", "tag": "x", "path": "/etc/shadow"}]}}`)); err == nil {
		t.Fatal("unsafe config reached the core")
	}
	if !c.Running() {
		t.Fatal("info over the socket")
	}
}

// Other users are refused even when the socket file lets them connect:
// the kernel's peer credentials decide.
func TestServeRefusesOtherUsers(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getuid() != 0 {
		t.Skip("needs root on Linux to connect as another user")
	}
	sock, _ := serve(t, 4242)
	if err := os.Chmod(sock, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(sock), 0o755); err != nil {
		t.Fatal(err)
	}
	py := `import socket,sys
s=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM); s.connect(sys.argv[1])
s.sendall(b"POST /info HTTP/1.1\r\nHost: h\r\nContent-Length: 2\r\n\r\n{}")
s.settimeout(3)
try:
    d=s.recv(100)
except Exception:
    d=b""
sys.exit(0 if d.startswith(b"HTTP/1.1 200") else 3)`
	cmd := exec.Command("python3", "-c", py, sock)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	err := cmd.Run()
	if err == nil {
		t.Fatal("uid 65534 got an answer from a helper owned by uid 4242")
	}
	// Root (the test itself) is allowed.
	if !remote.Dial(sock).Running() && remote.Dial(sock).Ping(context.Background()) != nil {
		t.Fatal("root refused")
	}
}

func TestTUNDNS(t *testing.T) {
	cases := map[string]string{
		`{"inbounds": [{"type": "tun"}, {"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": 53}]}`: "127.0.0.1",
		`{"inbounds": [{"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": 53}]}`:                  "",
		`{"inbounds": [{"type": "tun"}, {"type": "direct", "tag": "dns-in", "listen": "0.0.0.0", "listen_port": 53}]}`:   "",
		`{"inbounds": [{"type": "tun"}]}`: "",
	}
	for cfg, want := range cases {
		if got := tunDNS([]byte(cfg)); got != want {
			t.Errorf("%s: %q, want %q", cfg, got, want)
		}
	}
}

func TestNetworkJournal(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Unix helper")
	}
	sock, _ := serve(t, os.Getuid())
	c := remote.Dial(sock)
	b, err := c.NetworkState()
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v) != 0 {
		t.Fatal("unexpected journal for a fresh test helper")
	}
}

type reloadFailCore struct {
	fakeCore
	checkFails bool
}

func (f *reloadFailCore) Check([]byte) error {
	if f.checkFails {
		return fmt.Errorf("check rejected")
	}
	return nil
}
func (f *reloadFailCore) Start([]byte) error { return fmt.Errorf("reload rejected") }
func (f *reloadFailCore) Running() bool      { return true }
func TestReloadKeepsLiveRecoveryState(t *testing.T) {
	for _, checkFails := range []bool{false, true} {
		t.Run(fmt.Sprint(checkFails), func(t *testing.T) {
			dir := t.TempDir()
			record := []byte("{invalid recovery record")
			if err := os.WriteFile(dnsBackupPath(dir), record, 0600); err != nil {
				t.Fatal(err)
			}
			flushed := false
			f := &filtered{Core: &reloadFailCore{checkFails: checkFails}, home: dir, dir: dir, flush: func() { flushed = true }}
			err := f.Start([]byte(`{}`))
			if err == nil || strings.Contains(err.Error(), "recovery") {
				t.Fatal("failed reload touched recovery state", err)
			}
			got, _ := os.ReadFile(dnsBackupPath(dir))
			if string(got) != string(record) || flushed {
				t.Fatal("changed live recovery state")
			}
		})
	}
}
