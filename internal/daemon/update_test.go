package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"github.com/chenhg5/linker/internal/update"
	"github.com/chenhg5/linker/internal/version"
)

func TestUpdateCheckDownloadInstall(t *testing.T) {
	asset := update.AssetName("v9.0.0", runtime.GOOS, runtime.GOARCH)
	if asset == "" {
		asset = "Linker_v9.0.0_macos.dmg" // Linux: no app asset; the flow below checks that
	}
	payload := []byte("new linker")
	sum := sha256.Sum256(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		switch r.URL.Path {
		case "/latest":
			w.Write([]byte(`{"tag_name":"v9.0.0","html_url":"https://example/r","body":"- great things","published_at":"2026-12-01T00:00:00Z","assets":[` +
				`{"name":"` + asset + `","browser_download_url":"` + base + `/asset"},{"name":"SHA256SUMS","browser_download_url":"` + base + `/sums"}]}`))
		case "/asset":
			w.Write(payload)
		case "/sums":
			w.Write([]byte(hex.EncodeToString(sum[:]) + "  " + asset + "\n"))
		}
	}))
	defer srv.Close()
	old := version.Version
	version.Version = "v0.3.0"
	defer func() { version.Version = old }()

	var installed string
	var on bool
	s, err := New(Config{Home: t.TempDir(), Core: fakeCore{on: &on}, SystemProxy: nopProxy{}, UpdateAPI: srv.URL + "/latest",
		InstallUpdate: func(p string) error { installed = p; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	info := s.UpdateInfo(context.Background(), true)
	if !info.Newer || info.Latest != "v9.0.0" || info.Notes != "- great things" || info.Error != "" {
		t.Fatalf("check: %+v", info)
	}
	if update.AssetName("v9.0.0", runtime.GOOS, runtime.GOARCH) == "" {
		// This system has no app release: nothing to download.
		if _, err := s.DownloadUpdate(context.Background()); err == nil {
			t.Fatal("download on a system without an app asset")
		}
		return
	}
	if !info.CanInstall || info.Asset != asset {
		t.Fatalf("asset: %+v", info)
	}
	got, err := s.InstallUpdate(context.Background())
	if err != nil || !got.Downloaded || installed == "" {
		t.Fatalf("install: %+v %v (installed %q)", got, err, installed)
	}

	// A preview build does not update itself.
	p, _ := New(Config{Home: t.TempDir(), Core: fakeCore{on: &on}, SystemProxy: nopProxy{}, UpdateAPI: srv.URL + "/latest", NoUpdates: "preview build"})
	if i := p.UpdateInfo(context.Background(), true); i.Disabled == "" || i.Latest != "" {
		t.Fatalf("preview: %+v", i)
	}
}
