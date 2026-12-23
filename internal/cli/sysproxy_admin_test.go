package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/daemon"
)

// `core start --system-proxy` that started the core but not the system
// proxy, because macOS asks for an administrator, fails as `sysproxy
// enable` does: the reason code, a suggestion, not retryable. A start
// whose proxy came on, or failed for no known reason, is a plain change.
func TestCoreStartSaysWhyTheSystemProxyIsOff(t *testing.T) {
	for _, c := range []struct {
		name   string
		ch     api.Change
		code   int
		reason string
	}{
		{"admin", api.Change{Applied: true, Summary: "core started on 127.0.0.1:7890", Warnings: []string{"system proxy: macOS lets only an administrator change the system proxy: networksetup -setwebproxy: macOS asks for an administrator"}, SystemProxyReason: api.ReasonSysProxyAdmin}, ExitUnavailable, api.ReasonSysProxyAdmin},
		{"proxy on", api.Change{Applied: true, Summary: "core started on 127.0.0.1:7890; system proxy on"}, ExitOK, ""},
		{"other failure", api.Change{Applied: true, Summary: "core started on 127.0.0.1:7890", Warnings: []string{"system proxy: no such service"}}, ExitOK, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(c.ch)
			}))
			defer srv.Close()
			home := t.TempDir()
			ep, _ := json.Marshal(daemon.Endpoint{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: "fixture"})
			if err := os.WriteFile(filepath.Join(home, "daemon.json"), ep, 0o600); err != nil {
				t.Fatal(err)
			}
			code, _, errs := mainOut("--home", home, "core", "start", "--system-proxy")
			if code != c.code {
				t.Fatalf("exit %d, stderr %s", code, errs)
			}
			if c.reason == "" {
				return
			}
			var e api.Error
			if err := json.Unmarshal([]byte(errs), &e); err != nil {
				t.Fatalf("%v: %s", err, errs)
			}
			if e.Code != api.CodeUnavailable || e.ReasonCode != c.reason || e.Retryable || !strings.Contains(e.Suggestion, "enhanced mode") ||
				!strings.Contains(e.Message, "the core started") || !strings.Contains(e.Message, "administrator") {
				t.Fatalf("%+v", e)
			}
		})
	}
}
