package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXDGAutostart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPIMAGE", "")
	if on, err := Enabled(); err != nil || on {
		t.Fatalf("before: %v %v", on, err)
	}
	if err := Set(true, `/opt/My "Apps"/linker-app`, false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "autostart", Label+".desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `Exec="/opt/My \"Apps\"/linker-app"`) || !strings.Contains(string(b), "Type=Application") {
		t.Fatalf("entry:\n%s", b)
	}
	if on, _ := Enabled(); !on {
		t.Fatal("not enabled")
	}
	t.Setenv("APPIMAGE", "/home/me/Linker 100%.AppImage")
	if err := Set(true, "/tmp/.mount_x/usr/bin/linker-app", true); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, "autostart", Label+".desktop"))
	if !strings.Contains(string(b), `Exec="/home/me/Linker 100%%.AppImage" --hidden`+"\n") {
		t.Fatalf("AppImage entry, silent:\n%s", b)
	}
	if err := Set(false, "", false); err != nil {
		t.Fatal(err)
	}
	if on, _ := Enabled(); on {
		t.Fatal("still enabled")
	}
}
