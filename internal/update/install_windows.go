package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// InstallWindows replaces exe with newExe (checksum verified) once process
// pid exits, putting the old one back if the copy fails, and with relaunch
// starts it again. A hidden PowerShell script does the swap; the caller
// then quits.
func InstallWindows(newExe, exe string, pid int, relaunch bool) error {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	start := ""
	if relaunch {
		start = "Start-Process $exe"
	}
	script := filepath.Join(filepath.Dir(newExe), "install.ps1")
	body := fmt.Sprintf(`$exe = %s
$new = %s
Wait-Process -Id %d -ErrorAction SilentlyContinue
Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue
Move-Item $exe "$exe.old" -Force
try { Copy-Item $new $exe -Force -ErrorAction Stop; Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue }
catch { Move-Item "$exe.old" $exe -Force }
%s
`, q(exe), q(newExe), pid, start)
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200, HideWindow: true} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	return cmd.Start()
}
