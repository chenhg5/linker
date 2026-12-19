package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Process creation flags. powershell.exe is a console program: started
// with DETACHED_PROCESS (no console at all) and no redirected standard
// handles it exits at once, without running its script, and still reports
// success (#242). CREATE_NO_WINDOW gives it a console that is never shown.
const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// installerStartWait is how long InstallWindows waits for the script to
// say it is running before giving up (the app then stays open).
var installerStartWait = 20 * time.Second

// InstallWindows replaces exe with newExe (checksum verified) once process
// pid exits, putting the old one back if the copy fails, and with relaunch
// starts it again. A hidden PowerShell script does the swap; the caller
// then quits. It returns only once the script has started, so a script
// that never runs leaves the app open with an error instead of quitting
// without updating.
func InstallWindows(newExe, exe string, pid int, relaunch bool) error {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	start := ""
	if relaunch {
		start = "Start-Process $exe"
	}
	script := filepath.Join(filepath.Dir(newExe), "install.ps1")
	started := script + ".started"
	os.Remove(started)
	// Once the copy is in place, the downloaded update executable and
	// older ones in the same folder are stale: the installed Linker.exe
	// is the one that runs now (#294).
	body := fmt.Sprintf(`Set-Content -LiteralPath %s -Value $PID
$exe = %s
$new = %s
$updates = Split-Path -Parent $new
Wait-Process -Id %d -ErrorAction SilentlyContinue
Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue
Move-Item $exe "$exe.old" -Force
try {
  Copy-Item $new $exe -Force -ErrorAction Stop
  Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue
  Get-ChildItem -LiteralPath $updates -Filter '%s' -File -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
}
catch { Move-Item "$exe.old" $exe -Force }
%s
`, q(started), q(exe), q(newExe), pid, UpdateExePattern, start)
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow | createNewProcessGroup, HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.After(installerStartWait)
	for {
		if _, err := os.Stat(started); err == nil {
			return nil
		}
		select {
		case err := <-exited:
			// It may have written the file just before it ended.
			if _, serr := os.Stat(started); serr == nil {
				return nil
			}
			if err == nil {
				err = errors.New("it ended without running")
			}
			return fmt.Errorf("the update installer did not start: %w", err)
		case <-deadline:
			cmd.Process.Kill()
			return errors.New("the update installer did not start in time")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
