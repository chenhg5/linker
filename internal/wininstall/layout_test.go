package wininstall

import (
	"path/filepath"
	"testing"
)

func TestLayoutPaths(t *testing.T) {
	l := NewLayout("/local", "/roaming", "/home/u", "/roaming/linker")
	checks := []struct{ name, got, want string }{
		{"install dir", l.InstallDir(), filepath.Join("/local", "Programs", "Linker")},
		{"install exe", l.InstallExe(), filepath.Join("/local", "Programs", "Linker", "Linker.exe")},
		{"updates dir", l.UpdatesDir(), filepath.Join("/roaming/linker", "updates")},
		{"shortcut", l.StartMenuShortcut(), filepath.Join("/roaming", "Microsoft", "Windows", "Start Menu", "Programs", "Linker.lnk")},
		{"uninstall key", l.UninstallKey(), `Software\Microsoft\Windows\CurrentVersion\Uninstall\Linker`},
		{"cli shim", l.CLIShim(), filepath.Join("/home/u", ".local", "bin", "linker.exe")},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if !l.Valid() {
		t.Error("Valid = false for a full layout")
	}
	if (Layout{LocalAppData: "/local"}).Valid() {
		t.Error("Valid = true with missing folders")
	}
}

func TestLayoutUninstallKeyOverride(t *testing.T) {
	l := NewLayout("/l", "/r", "/h", "/d")
	l.UninstallKeyPath = `Software\Test\LinkerTest`
	if got := l.UninstallKey(); got != l.UninstallKeyPath {
		t.Errorf("UninstallKey = %q, want the override", got)
	}
}

func TestSamePath(t *testing.T) {
	if !samePath(`C:\Users\Me\AppData\Local\Programs\Linker\Linker.exe`, `c:\users\me\appdata\local\programs\linker\LINKER.EXE`, true) {
		t.Error("windows paths differing only in case should match")
	}
	if samePath(`C:\a\Linker.exe`, `C:\b\Linker.exe`, true) {
		t.Error("different folders matched")
	}
	if samePath(`/opt/a/Linker`, `/opt/a/linker`, false) {
		t.Error("case-sensitive paths matched")
	}
	if !samePath(`/opt/a/./Linker`, `/opt/a/Linker`, false) {
		t.Error("uncleaned path did not match")
	}
}

func TestIsUninstallArgs(t *testing.T) {
	if !IsUninstallArgs([]string{"--uninstall"}) {
		t.Error("--uninstall not recognised")
	}
	if IsUninstallArgs(nil) || IsUninstallArgs([]string{"--uninstall-helper"}) || IsUninstallArgs([]string{"--home"}) {
		t.Error("unrelated arguments taken for --uninstall")
	}
	if !IsUninstallArgs([]string{"--home", "x", "--uninstall"}) {
		t.Error("--uninstall beside other arguments not recognised")
	}
}
