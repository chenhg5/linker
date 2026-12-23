package singbox

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAppNamedAfterRouting: without a rule that needs the app, sing-box
// routes a connection without looking its app up; the core looks it up
// afterwards, and the open connection and then the closed one show it.
// With an app rule, sing-box looks it up first, as before.
func TestAppNamedAfterRouting(t *testing.T) {
	srv, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	go func() {
		for {
			c, err := srv.Accept()
			if err != nil {
				return
			}
			go func() {
				_, _ = io.Copy(io.Discard, c)
				_ = c.Close()
			}()
		}
	}()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app := strings.TrimSuffix(filepath.Base(exe), ".exe")

	for _, tc := range []struct {
		name, rules string
		router      bool // sing-box looks the app up before routing
	}{
		{"no app rule", `[]`, false},
		{"app rule", `[{"process_name":["no-such-app"],"action":"reject"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := freePort(t)
			cfg := fmt.Sprintf(`{"log":{"level":"error"},
"inbounds":[{"type":"mixed","tag":"mixed-in","listen":"127.0.0.1","listen_port":%d}],
"outbounds":[{"type":"direct","tag":"DIRECT"}],
"route":{"rules":%s,"final":"DIRECT"}}`, port, tc.rules)
			c := New()
			if err := c.Start([]byte(cfg)); err != nil {
				t.Fatal(err)
			}
			defer c.Stop()
			if c.owner == nil {
				t.Skip("no way to name a connection's app on this system")
			}
			if got := c.owner.routerLooks(); got != tc.router {
				t.Fatalf("sing-box looks apps up: %v, want %v", got, tc.router)
			}
			conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", srv.Addr(), srv.Addr())
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("CONNECT: %v %v", resp, err)
			}
			named := func(p string) bool {
				return strings.TrimSuffix(filepath.Base(p), ".exe") == app
			}
			var open string
			deadline := time.Now().Add(5 * time.Second)
			for open == "" && time.Now().Before(deadline) {
				list, err := c.Connections()
				if err != nil {
					t.Fatal(err)
				}
				for _, x := range list {
					if x.DestPort == fmt.Sprint(srv.Addr().(*net.TCPAddr).Port) && x.Process != "" {
						open = x.Process
					}
				}
				time.Sleep(20 * time.Millisecond)
			}
			if !named(open) {
				t.Fatalf("open connection's app: %q, want %s", open, app)
			}
			_ = conn.Close()
			var closed string
			deadline = time.Now().Add(5 * time.Second)
			for closed == "" && time.Now().Before(deadline) {
				list, _, err := c.ClosedConnections(0)
				if err != nil {
					t.Fatal(err)
				}
				for _, x := range list {
					if x.DestPort == fmt.Sprint(srv.Addr().(*net.TCPAddr).Port) {
						closed = x.Process
					}
				}
				time.Sleep(20 * time.Millisecond)
			}
			if !named(closed) {
				t.Fatalf("closed connection's app: %q, want %s", closed, app)
			}
		})
	}
}
