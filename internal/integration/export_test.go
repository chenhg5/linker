package integration

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/export"
	"github.com/chenhg5/linker/internal/node"
)

// TestNodeShareAndExport runs node share and node export through the
// daemon, its API and the CLI. All credentials are made up.
func TestNodeShareAndExport(t *testing.T) {
	h := newHarness(t)
	const ssSecret, subSecret, snellSecret = "share-secret-1", "sub-secret-2", "snell-secret-3"
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "proxies:\n  - {name: Sub HK, type: trojan, server: hk.example.com, port: 443, password: "+subSecret+"}\n")
	}))
	defer sub.Close()
	h.ok(nil, "sub", "add", "--name", "air", "--url", sub.URL)
	h.ok(nil, "node", "import", "--text", "ss://aes-128-gcm:"+ssSecret+"@1.2.3.4:8388#Mine")
	h.ok(nil, "node", "import", "--text", "proxies:\n  - {name: Snelly, type: snell, server: sn.example.com, port: 443, psk: "+snellSecret+", version: 4}\n")

	// Share: placeholders by default, the real link with --secrets.
	var sh api.NodeShare
	h.ok(&sh, "node", "share", "--name", "Mine")
	if n, err := node.ParseURI(sh.URI); err != nil || n.Password != node.PlaceholderPassword || strings.Contains(sh.URI, ssSecret) || sh.Secrets || len(sh.Warnings) != 0 {
		t.Fatalf("share without secrets: %+v %v", sh, err)
	}
	h.ok(&sh, "node", "share", "--name", "Mine", "--secrets")
	if n, err := node.ParseURI(sh.URI); err != nil || n.Password != ssSecret || n.Name != "Mine" || !sh.Secrets {
		t.Fatalf("share with secrets: %+v %v", sh, err)
	}
	h.ok(&sh, "node", "share", "--name", "Sub HK")
	if sh.Source != "subscription:air" || len(sh.Warnings) != 1 || !strings.Contains(sh.Warnings[0], "subscription") {
		t.Fatalf("subscription node share: %+v", sh)
	}
	if code, _, errs := h.run("node", "share", "--name", "Snelly"); code != cli.ExitUnsupported || !strings.Contains(errs, "Clash") {
		t.Fatalf("snell share: exit %d %s", code, errs)
	}
	if code, _, _ := h.run("node", "share", "--name", "Ghost"); code != cli.ExitNotFound {
		t.Fatalf("unknown node: exit %d", code)
	}

	// Export to a file: placeholders and a normal mode without secrets,
	// 0600 with them; the subscription node is flagged.
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.yaml")
	var res struct {
		export.Result
		Output string `json:"output"`
	}
	h.ok(&res, "node", "export", "--format", "clash", "--output", plain)
	b, _ := os.ReadFile(plain)
	if strings.Contains(string(b), ssSecret) || strings.Contains(string(b), subSecret) || !strings.Contains(string(b), node.PlaceholderPassword) ||
		len(res.FromSubscription) != 1 || res.FromSubscription[0].Subscription != "air" || len(res.Nodes) != 3 {
		t.Fatalf("export without secrets: %+v\n%s", res.Result, b)
	}
	secret := filepath.Join(dir, "secret.yaml")
	h.ok(&res, "node", "export", "--format", "clash", "--secrets", "--output", secret)
	b, _ = os.ReadFile(secret)
	if !strings.Contains(string(b), ssSecret) || !strings.Contains(string(b), "# from subscription \"air\"") {
		t.Fatalf("export with secrets:\n%s", b)
	}
	if fi, err := os.Stat(secret); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("secret export mode: %v %v", fi.Mode(), err)
	}
	if imported, err := node.ParseSubscription(b); err != nil || len(imported.Nodes) != 3 {
		t.Fatalf("export does not import back: %v", err)
	}

	// Links, for chosen nodes; snell has no link and is skipped with a reason.
	h.ok(&res, "node", "export", "--format", "links", "--name", "Mine", "--name", "Snelly", "--secrets")
	dec, _ := base64.StdEncoding.DecodeString(res.Content)
	if !strings.HasPrefix(string(dec), "ss://") || len(res.Skipped) != 1 || res.Skipped[0].Name != "Snelly" {
		t.Fatalf("links export: %+v %s", res.Result, dec)
	}
	h.ok(&res, "node", "export", "--format", "singbox")
	if !strings.Contains(res.Content, `"outbounds"`) || strings.Contains(res.Content, ssSecret) {
		t.Fatalf("sing-box export: %s", res.Content)
	}
	if code, _, _ := h.run("node", "export", "--format", "nope"); code != cli.ExitUsage {
		t.Fatalf("bad format: exit %d", code)
	}
	if code, _, _ := h.run("node", "export", "--format", "clash", "--name", "Ghost"); code != cli.ExitNotFound {
		t.Fatalf("unknown node: exit %d", code)
	}
}
