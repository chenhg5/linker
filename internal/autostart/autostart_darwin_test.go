package autostart

import (
	"os"
	"strings"
	"testing"
)

func TestBundleOf(t *testing.T) {
	if got := bundleOf("/Applications/Linker.app/Contents/MacOS/linker-app"); got != "/Applications/Linker.app" {
		t.Fatalf("got %q", got)
	}
	if got := bundleOf("/usr/local/bin/linker"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestSetAndClear(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Set(true, "/usr/local/bin/linker"); err == nil {
		t.Fatal("expected error outside a bundle")
	}
	if err := Set(true, "/Applications/Linker.app/Contents/MacOS/linker-app"); err != nil {
		t.Fatal(err)
	}
	on, err := Enabled()
	if err != nil || !on {
		t.Fatalf("enabled = %v, %v", on, err)
	}
	p, _ := plistPath()
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "<string>/Applications/Linker.app</string>") {
		t.Fatalf("plist:\n%s", b)
	}
	if err := Set(false, ""); err != nil {
		t.Fatal(err)
	}
	if on, _ := Enabled(); on {
		t.Fatal("still enabled")
	}
}
