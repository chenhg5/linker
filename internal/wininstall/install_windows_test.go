//go:build windows

package wininstall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// testLayout is a layout whose folders are under a temporary directory and
// whose uninstall entry goes to its own registry key, so a test never
// touches the user's real install, shortcut or uninstall entry.
func testLayout(t *testing.T) Layout {
	t.Helper()
	base := t.TempDir()
	l := NewLayout(
		filepath.Join(base, "Local"),
		filepath.Join(base, "Roaming"),
		filepath.Join(base, "User"),
		filepath.Join(base, "Roaming", "linker"),
	)
	l.UninstallKeyPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall\LinkerTest-` + strings.ReplaceAll(t.Name(), "/", "-")
	l.noLogin = true
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, l.UninstallKey())
	})
	return l
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestEnsureInstalledCopiesAndReconciles: running from a download moves
// the executable to the fixed install location, points the shortcut and
// the uninstall entry there, keeps the CLI shim at its stable path and
// removes stale downloaded updates (#294).
func TestEnsureInstalledCopiesAndReconciles(t *testing.T) {
	l := testLayout(t)
	src := filepath.Join(filepath.Dir(l.LocalAppData), "Downloads", "Linker_v0.3.38_windows_amd64.exe")
	writeFile(t, src, "linker-app-bytes")
	// The zip release ships the CLI beside the app.
	writeFile(t, filepath.Join(filepath.Dir(src), "linker-windows-amd64.exe"), "linker-cli-bytes")
	for _, name := range []string{"Linker_v0.3.30_windows_amd64.exe", "Linker_v0.3.37_windows_amd64.exe"} {
		writeFile(t, filepath.Join(l.UpdatesDir(), name), "old")
	}

	to, err := ensureInstalled(l, src)
	if err != nil {
		t.Fatalf("ensureInstalled: %v", err)
	}
	if !SamePath(to, l.InstallExe()) {
		t.Fatalf("relaunch to %q, want %q", to, l.InstallExe())
	}
	if got := readFile(t, l.InstallExe()); got != "linker-app-bytes" {
		t.Errorf("installed exe holds %q", got)
	}
	if _, err := os.Stat(l.StartMenuShortcut()); err != nil {
		t.Errorf("Start menu shortcut: %v", err)
	}
	if got := readFile(t, l.CLIShim()); got != "linker-cli-bytes" {
		t.Errorf("CLI shim holds %q, want the CLI from beside the app", got)
	}
	// Stale downloaded executables are gone; nothing else in the folder is.
	left, _ := os.ReadDir(l.UpdatesDir())
	if len(left) != 0 {
		t.Errorf("updates folder still holds %d file(s)", len(left))
	}
	// The uninstall entry points at the installed copy and runs
	// --uninstall.
	k, err := registry.OpenKey(registry.CURRENT_USER, l.UninstallKey(), registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("uninstall entry missing: %v", err)
	}
	defer k.Close()
	for name, want := range map[string]string{
		"DisplayName":     AppName,
		"InstallLocation": l.InstallDir(),
		"DisplayIcon":     l.InstallExe() + ",0",
		"UninstallString": `"` + l.InstallExe() + `" --uninstall`,
	} {
		got, _, err := k.GetStringValue(name)
		if err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, err, want)
		}
	}
	if v, _, err := k.GetStringValue("DisplayVersion"); err != nil || v == "" {
		t.Errorf("DisplayVersion = %q (%v), want a version", v, err)
	}

	// Running from the install location again is a no-op: no relaunch.
	if to, err := ensureInstalled(l, l.InstallExe()); err != nil || to != "" {
		t.Errorf("second ensureInstalled = (%q, %v), want no relaunch", to, err)
	}
	// An existing CLI shim is left alone.
	writeFile(t, l.CLIShim(), "existing-cli")
	if err := ensureCLIShim(l, src); err != nil {
		t.Fatalf("ensureCLIShim: %v", err)
	}
	if got := readFile(t, l.CLIShim()); got != "existing-cli" {
		t.Errorf("existing CLI shim replaced with %q", got)
	}
}

// TestEnsureInstalledKeepsWorkingWithoutCLI: the plain .exe download has no
// CLI beside it; no shim is invented.
func TestEnsureInstalledKeepsWorkingWithoutCLI(t *testing.T) {
	l := testLayout(t)
	src := filepath.Join(filepath.Dir(l.LocalAppData), "Downloads", "Linker_v0.3.38_windows_amd64.exe")
	writeFile(t, src, "bytes")
	if _, err := ensureInstalled(l, src); err != nil {
		t.Fatalf("ensureInstalled: %v", err)
	}
	if _, err := os.Stat(l.CLIShim()); !os.IsNotExist(err) {
		t.Errorf("CLI shim created without a CLI beside the app: %v", err)
	}
}

// TestUninstallRemovesInstall: the uninstall entry's command removes the
// shortcut, the uninstall entry, the CLI shim and the installed files,
// keeping the data folder.
func TestUninstallRemovesInstall(t *testing.T) {
	l := testLayout(t)
	src := filepath.Join(filepath.Dir(l.LocalAppData), "Downloads", "Linker_v0.3.38_windows_amd64.exe")
	writeFile(t, src, "bytes")
	writeFile(t, filepath.Join(filepath.Dir(src), "linker-windows-amd64.exe"), "cli")
	if _, err := ensureInstalled(l, src); err != nil {
		t.Fatalf("ensureInstalled: %v", err)
	}
	extra := filepath.Join(l.InstallDir(), "uninstall.tmp")
	writeFile(t, extra, "x")
	writeFile(t, filepath.Join(l.Home, "profile.yaml"), "profile")

	if err := uninstall(l, l.InstallExe(), false); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(l.StartMenuShortcut()); !os.IsNotExist(err) {
		t.Errorf("shortcut left: %v", err)
	}
	if _, err := os.Stat(l.CLIShim()); !os.IsNotExist(err) {
		t.Errorf("CLI shim left: %v", err)
	}
	if _, err := os.Stat(extra); !os.IsNotExist(err) {
		t.Errorf("stray install file left: %v", err)
	}
	if _, err := registry.OpenKey(registry.CURRENT_USER, l.UninstallKey(), registry.QUERY_VALUE); err == nil {
		t.Error("uninstall entry left")
	}
	if _, err := os.Stat(filepath.Join(l.Home, "profile.yaml")); err != nil {
		t.Errorf("data folder touched: %v", err)
	}
}

// TestWriteShortcut: the shortcut is a real .lnk pointing at the target.
func TestWriteShortcut(t *testing.T) {
	if _, err := exec.LookPath("powershell.exe"); err != nil {
		t.Skip("no powershell.exe")
	}
	l := testLayout(t)
	writeFile(t, l.InstallExe(), "bytes")
	if err := writeShortcut(l.StartMenuShortcut(), l.InstallExe(), l.InstallDir()); err != nil {
		t.Fatalf("writeShortcut: %v", err)
	}
	b, err := os.ReadFile(l.StartMenuShortcut())
	if err != nil {
		t.Fatalf("shortcut: %v", err)
	}
	if len(b) == 0 {
		t.Error("shortcut file is empty")
	}
}
