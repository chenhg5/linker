package appicon

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func iconSource(exe string) string {
	if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		return ""
	}
	return exe
}

// ps extracts the icon Explorer shows for the executable.
const ps = `param($src, $out)
Add-Type -AssemblyName System.Drawing
$i = [System.Drawing.Icon]::ExtractAssociatedIcon($src)
if ($i -eq $null) { exit 1 }
$i.ToBitmap().Save($out, [System.Drawing.Imaging.ImageFormat]::Png)`

func extract(src, out string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	script := "& {" + ps + "} " + quote(src) + " " + quote(out)
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

// quote makes a PowerShell single-quoted string.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
