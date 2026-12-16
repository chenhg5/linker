package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		cur, latest string
		want        bool
	}{
		{"v0.2.0", "v0.3.0", true},
		{"v0.3.0", "v0.3.0", false},
		{"v0.3.1", "v0.3.0", false},
		{"v0.9.9", "v1.0.0", true},
		{"v0.2.0-3-gabcdef", "v0.3.0", true},
		{"v0.3.0-2-gabcdef", "v0.3.0", false},
		{"3b9eb8f", "v0.3.0", false}, // development build
		{"dev", "v9.0.0", false},
		{"v0.3.0", "garbage", false},
	}
	for _, c := range cases {
		if got := Newer(c.cur, c.latest); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.cur, c.latest, got)
		}
	}
}

func TestAssetName(t *testing.T) {
	if n := AssetName("v0.3.0", "darwin", "arm64"); n != "Linker_v0.3.0_macos.dmg" {
		t.Fatal(n)
	}
	if n := AssetName("v0.3.0", "windows", "arm64"); n != "Linker_v0.3.0_windows_arm64.exe" {
		t.Fatal(n)
	}
	if n := AssetName("v0.3.0", "windows", "amd64"); n != "Linker_v0.3.0_windows_amd64.exe" {
		t.Fatal(n)
	}
	t.Setenv("APPIMAGE", "")
	if n := AssetName("v0.3.0", "linux", "amd64"); n != "" {
		t.Fatalf(".deb install: %s", n)
	}
	t.Setenv("APPIMAGE", "/home/me/Applications/Linker.AppImage")
	if n := AssetName("v0.3.0", "linux", "arm64"); n != "Linker_v0.3.0_linux_arm64.AppImage" {
		t.Fatal(n)
	}
}

func TestLatestChecksumDownload(t *testing.T) {
	payload := []byte("pretend this is a dmg")
	sum := sha256.Sum256(payload)
	sums := hex.EncodeToString(sum[:]) + "  Linker_v0.3.0_macos.dmg\n" + "00  other\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://example/r","body":"notes","published_at":"2026-12-01T00:00:00Z",
				"assets":[{"name":"Linker_v0.3.0_macos.dmg","browser_download_url":"` + "http://" + r.Host + `/dmg"},
				          {"name":"SHA256SUMS","browser_download_url":"` + "http://" + r.Host + `/sums"}]}`))
		case "/dmg":
			w.Write(payload)
		case "/sums":
			w.Write([]byte(sums))
		case "/bad":
			w.Write([]byte("tampered"))
		}
	}))
	defer srv.Close()
	get := func(ctx context.Context, u string) ([]byte, error) {
		resp, err := http.Get(u)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b := make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(buf)
			b = append(b, buf[:n]...)
			if err != nil {
				break
			}
		}
		return b, nil
	}
	r, err := Latest(context.Background(), get, srv.URL+"/latest")
	if err != nil || r.Tag != "v0.3.0" || r.Notes != "notes" || len(r.Assets) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	s, _ := get(context.Background(), r.Assets["SHA256SUMS"])
	want, err := Checksum(s, "Linker_v0.3.0_macos.dmg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Checksum(s, "missing"); err == nil {
		t.Fatal("missing file found")
	}
	dir := t.TempDir()
	p, err := Download(context.Background(), http.DefaultClient, r.Assets["Linker_v0.3.0_macos.dmg"], dir, "Linker_v0.3.0_macos.dmg", want)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != string(payload) {
		t.Fatal("content")
	}
	// A file that does not match its checksum is refused and removed.
	if _, err := Download(context.Background(), http.DefaultClient, srv.URL+"/bad", dir, "bad.dmg", want); err == nil {
		t.Fatal("tampered download accepted")
	}
	if _, err := os.Stat(dir + "/bad.dmg"); !os.IsNotExist(err) {
		t.Fatal("tampered file left behind")
	}
}

// The release's asset sizes are kept, so download progress has a total
// before (or without) the server's Content-Length.
func TestLatestKeepsAssetSizes(t *testing.T) {
	body := []byte(`{"tag_name":"v0.3.0","html_url":"https://example/r","published_at":"2026-12-01T00:00:00Z",
		"assets":[{"name":"Linker_v0.3.0_macos.dmg","browser_download_url":"https://example/dmg","size":45600000},
		          {"name":"SHA256SUMS","browser_download_url":"https://example/sums"}]}`)
	r, err := Latest(context.Background(), func(context.Context, string) ([]byte, error) { return body, nil }, "x")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Sizes["Linker_v0.3.0_macos.dmg"]; got != 45600000 {
		t.Fatalf("size = %d", got)
	}
	if _, ok := r.Sizes["SHA256SUMS"]; ok {
		t.Fatal("an asset without a size should have no entry")
	}
}

// A server that stops sending is given up on after StallTimeout, not
// waited on until the client's timeout.
func TestDownloadGivesUpOnStall(t *testing.T) {
	old := StallTimeout
	StallTimeout = 200 * time.Millisecond
	defer func() { StallTimeout = old }()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	start := time.Now()
	_, err := Download(context.Background(), srv.Client(), srv.URL, t.TempDir(), "f", "00")
	if err == nil || !strings.Contains(err.Error(), "stopped sending") {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
}
