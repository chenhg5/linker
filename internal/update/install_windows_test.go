package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestInstallWindowsReplacesExe runs the real installer script: once the
// (already finished) process is gone, the new file takes the old one's
// place (#242: the script never ran).
func TestInstallWindowsReplacesExe(t *testing.T) {
	if _, err := exec.LookPath("powershell.exe"); err != nil {
		t.Skip("no powershell.exe")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "Linker.exe")
	newExe := filepath.Join(dir, "updates", "Linker_new.exe")
	if err := os.MkdirAll(filepath.Dir(newExe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newExe, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := exec.Command("cmd.exe", "/c", "exit", "0")
	if err := done.Run(); err != nil {
		t.Fatal(err)
	}
	if err := InstallWindows(newExe, exe, done.ProcessState.Pid(), false); err != nil {
		t.Fatalf("InstallWindows: %v", err)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		b, _ := os.ReadFile(exe)
		if string(b) == "new" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("exe still holds %q", b)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		// The script removes the backup after a good copy; give it a moment.
		time.Sleep(2 * time.Second)
		if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
			t.Errorf("backup left behind: %v", err)
		}
	}
}
