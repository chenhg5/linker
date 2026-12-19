//go:build windows

package wininstall

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"

	"github.com/chenhg5/linker/internal/autostart"
	"github.com/chenhg5/linker/internal/update"
	"github.com/chenhg5/linker/internal/version"
)

// Process creation flags for the helper programs this file starts: no
// console window and its own process group, so it outlives Linker.
const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
	detachedProcess       = 0x00000008
)

// EnsureInstalled gives the running Linker a fixed installation (#294):
// the executable is copied to %LOCALAPPDATA%\Programs\Linker\Linker.exe
// when it runs from anywhere else (a downloaded file, an old update in
// %APPDATA%\linker\updates), the Start menu shortcut and the uninstall
// entry point at the installed copy, the `linker` CLI shim stays at its
// stable path, and old downloaded update executables are removed.
//
// It returns the path of the installed executable to start when this
// process runs from somewhere else: the caller starts it (with the same
// arguments) and quits, so the installed copy takes over. When it already
// runs from the install location the returned path is empty.
//
// Only a failure to copy is returned as an error. The shortcut, the
// uninstall entry and the cleanup are best effort: none of them may keep
// Linker from starting.
func EnsureInstalled(exe, home string) (string, error) {
	return ensureInstalled(DefaultLayout(home), exe)
}

func ensureInstalled(l Layout, exe string) (string, error) {
	if !l.Valid() || exe == "" {
		return "", nil
	}
	if err := os.MkdirAll(l.InstallDir(), 0o755); err != nil {
		return "", fmt.Errorf("create install folder: %w", err)
	}
	installed := l.InstallExe()
	migrating := !SamePath(exe, installed)
	if migrating {
		if err := copyFile(exe, installed); err != nil {
			return "", fmt.Errorf("copy Linker to %s: %w", installed, err)
		}
		// The login item names the executable: point it at the fixed
		// path, keeping whether it starts hidden.
		if on, _ := autostart.Enabled(); on && !l.noLogin {
			if err := autostart.Set(true, installed, loginHidden()); err != nil {
				log.Printf("install: login item: %v", err)
			}
		}
	}
	if err := writeShortcut(l.StartMenuShortcut(), installed, l.InstallDir()); err != nil {
		log.Printf("install: Start menu shortcut: %v", err)
	}
	if err := writeUninstallEntry(l); err != nil {
		log.Printf("install: uninstall entry: %v", err)
	}
	if err := ensureCLIShim(l, exe); err != nil {
		log.Printf("install: linker CLI shim: %v", err)
	}
	if migrating {
		// The executable that was just installed replaces the downloaded
		// ones; only now are they certainly stale.
		if removed := update.PruneUpdates(l.UpdatesDir(), ""); len(removed) > 0 {
			log.Printf("install: removed %d old update file(s) from %s", len(removed), l.UpdatesDir())
		}
		return installed, nil
	}
	return "", nil
}

// Uninstall removes the installation (#294): the Start menu shortcut, the
// uninstall entry, the CLI shim and the installed files, and finally the
// running executable itself once this process has exited. Linker's data
// folder (profile, subscriptions, logs) is left alone.
func Uninstall(exe, home string) error {
	return uninstall(DefaultLayout(home), exe, true)
}

func uninstall(l Layout, exe string, removeSelf bool) error {
	var errs []error
	if l.Valid() {
		if err := os.Remove(l.StartMenuShortcut()); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("shortcut: %w", err))
		}
		if err := removeUninstallEntry(l); err != nil {
			errs = append(errs, fmt.Errorf("uninstall entry: %w", err))
		}
		if err := os.Remove(l.CLIShim()); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("CLI shim: %w", err))
		}
		// Everything in the install folder except the running executable.
		if entries, err := os.ReadDir(l.InstallDir()); err == nil {
			for _, e := range entries {
				p := filepath.Join(l.InstallDir(), e.Name())
				if SamePath(p, exe) {
					continue
				}
				if err := os.RemoveAll(p); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", p, err))
				}
			}
			if removeSelf && removeSelfAfterExit(exe) == nil {
				return errors.Join(errs...)
			}
		}
	}
	return errors.Join(errs...)
}

// removeSelfAfterExit deletes the executable once the process has ended.
// CreateProcess may lock the image for a moment after exit, so cmd.exe
// waits a second first.
func removeSelfAfterExit(exe string) error {
	cmd := exec.Command("cmd.exe", "/c", "ping -n 2 127.0.0.1 >nul & del /f /q "+`"`+exe+`"`)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | createNewProcessGroup,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// copyFile copies src over dst through a temporary file in dst's folder,
// so a half-written Linker.exe can never replace a good one. An existing
// dst that is running cannot be replaced; that is an error for the caller
// to report (the installed copy will be refreshed on a later start).
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ensureCLIShim keeps the `linker` CLI at ~/.local/bin/linker.exe. That
// path is where tools and agents look for it; the app does not move it.
// When an existing release came with the CLI beside the app (the zip has
// linker-windows-amd64.exe), a copy is put there if the path is still
// empty. An existing file is never replaced.
func ensureCLIShim(l Layout, exe string) error {
	shim := l.CLIShim()
	if _, err := os.Stat(shim); err == nil {
		return nil
	}
	dir := filepath.Dir(exe)
	for _, name := range []string{"linker.exe", "linker-windows-amd64.exe"} {
		cand := filepath.Join(dir, name)
		if SamePath(cand, exe) {
			continue
		}
		if fi, err := os.Stat(cand); err != nil || fi.IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
			return err
		}
		return copyFile(cand, shim)
	}
	return nil
}

// loginHidden reports whether the login item currently starts Linker
// hidden (with autostart.HiddenArg).
func loginHidden() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autostart.Label)
	if err != nil {
		return false
	}
	return containsArg(strings.Fields(v), autostart.HiddenArg)
}

// writeShortcut makes the Start menu shortcut through the shell's
// shortcut object (WScript.Shell in a hidden PowerShell: the app has no
// COM shortcut code of its own).
func writeShortcut(lnk, target, workDir string) error {
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	script := fmt.Sprintf(
		`$s=(New-Object -ComObject WScript.Shell).CreateShortcut(%s); $s.TargetPath=%s; $s.WorkingDirectory=%s; $s.IconLocation=%s; $s.Description=%s; $s.Save()`,
		q(lnk), q(target), q(workDir), q(target+",0"), q(AppName))
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// writeUninstallEntry writes Linker's entry under
// HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall so Windows'
// "Apps & features" (and Start menu search) list it with an Uninstall
// button that runs `Linker.exe --uninstall`.
func writeUninstallEntry(l Layout) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, l.UninstallKey(), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	exe := l.InstallExe()
	values := []struct{ name, value string }{
		{"DisplayName", AppName},
		{"DisplayVersion", version.Version},
		{"Publisher", AppName},
		{"InstallLocation", l.InstallDir()},
		{"DisplayIcon", exe + ",0"},
		{"UninstallString", `"` + exe + `" --uninstall`},
		{"QuietUninstallString", `"` + exe + `" --uninstall`},
	}
	for _, v := range values {
		if err := k.SetStringValue(v.name, v.value); err != nil {
			return err
		}
	}
	if err := k.SetDWordValue("NoModify", 1); err != nil {
		return err
	}
	if err := k.SetDWordValue("NoRepair", 1); err != nil {
		return err
	}
	if fi, err := os.Stat(exe); err == nil {
		kb := uint32(fi.Size() / 1024)
		if kb == 0 {
			kb = 1
		}
		_ = k.SetDWordValue("EstimatedSize", kb)
	}
	return nil
}

func removeUninstallEntry(l Layout) error {
	err := registry.DeleteKey(registry.CURRENT_USER, l.UninstallKey())
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
