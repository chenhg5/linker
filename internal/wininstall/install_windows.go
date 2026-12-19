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
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/chenhg5/linker/internal/autostart"
	"github.com/chenhg5/linker/internal/sysproxy"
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
		// The login item this Linker set up goes with it.
		if _, err := RemoveLoginItemIfOurs(l, exe); err != nil {
			errs = append(errs, fmt.Errorf("login item: %w", err))
		}
		if err := os.Remove(l.StartMenuShortcut()); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("shortcut: %w", err))
		}
		if err := removeUninstallEntry(l); err != nil {
			errs = append(errs, fmt.Errorf("uninstall entry: %w", err))
		}
		// Only Linker's own CLI shim is removed; a file the person put
		// there themselves is kept.
		if _, err := RemoveCLIShimIfOurs(l); err != nil {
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

// DisableProxyIfLinkers turns the Windows system proxy off when it still
// points at Linker (listen, host:port): the uninstaller only cleans up
// what Linker set up, and another program's proxy is left alone (#287,
// #294). It returns whether it turned the proxy off.
func DisableProxyIfLinkers(listen string) (bool, error) {
	return disableProxyIfLinkers(sysproxy.Get, sysproxy.Disable, listen)
}

// disableProxyIfLinkers is DisableProxyIfLinkers with the system proxy
// reading and writing supplied, so it can be tested without touching the
// user's settings.
func disableProxyIfLinkers(get func() (sysproxy.Status, error), disable func() error, listen string) (bool, error) {
	if listen == "" {
		return false, nil
	}
	st, err := get()
	if err != nil {
		return false, err
	}
	if !st.Enabled || !ProxyPointsAtListen(st.Server, listen) {
		return false, nil
	}
	if err := disable(); err != nil {
		return false, err
	}
	return true, nil
}

// loginEntryTarget reads Linker's login item (the Run value) and returns
// the executable it starts and whether it starts hidden. ok is false
// when there is no entry.
func loginEntryTarget() (exe string, hidden, ok bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return "", false, false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autostart.Label)
	if err != nil {
		return "", false, false
	}
	return parseRunCommand(v)
}

// RemoveLoginItemIfOurs removes Linker's login item when it starts this
// Linker (exe) or the installed Linker.exe. Someone else's program in
// Linker's value, or a login item of another app, is left alone.
func RemoveLoginItemIfOurs(l Layout, exe string) (bool, error) {
	target, _, ok := loginEntryTarget()
	if !ok {
		return false, nil
	}
	if !SamePath(target, exe) && !(l.Valid() && SamePath(target, l.InstallExe())) {
		return false, nil
	}
	if err := autostart.Set(false, exe, false); err != nil {
		return true, err
	}
	return true, nil
}

// CLIShimIsLinkers reports whether the file at path is Linker's `linker`
// CLI, by its embedded version resource (not by its name). A file without
// version information, or one that is not Linker's CLI, is not ours to
// delete.
func CLIShimIsLinkers(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	product, err := fileVersionString(path, "ProductName")
	if err != nil {
		return false
	}
	desc, err := fileVersionString(path, "FileDescription")
	if err != nil {
		return false
	}
	original, err := fileVersionString(path, "OriginalFilename")
	if err != nil {
		return false
	}
	return cliVersionNameIsLinkers(product, desc, original)
}

// RemoveCLIShimIfOurs removes ~/.local/bin/linker.exe only when it is
// Linker's CLI (CLIShimIsLinkers); a shim the person made or another
// program's file stays.
func RemoveCLIShimIfOurs(l Layout) (bool, error) {
	shim := l.CLIShim()
	if !l.Valid() {
		return false, nil
	}
	if _, err := os.Stat(shim); err != nil {
		return false, nil
	}
	if !CLIShimIsLinkers(shim) {
		return false, nil
	}
	if err := os.Remove(shim); err != nil {
		return true, err
	}
	return true, nil
}

var (
	versionDLL                  = windows.NewLazySystemDLL("version.dll")
	procGetFileVersionInfoSizeW = versionDLL.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfoW     = versionDLL.NewProc("GetFileVersionInfoW")
	procVerQueryValueW          = versionDLL.NewProc("VerQueryValueW")
)

// fileVersionString reads one string from a PE file's version resource
// (for example FileDescription).
func fileVersionString(path, key string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	var ignored uint32
	size, _, callErr := procGetFileVersionInfoSizeW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&ignored)))
	if size == 0 {
		if callErr != syscall.Errno(0) {
			return "", callErr
		}
		return "", errors.New("no version information")
	}
	buf := make([]byte, size)
	ok, _, callErr := procGetFileVersionInfoW.Call(uintptr(unsafe.Pointer(p)), 0, size, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return "", callErr
	}
	// The version resource holds one string table per language and code
	// page; the translation table lists them.
	trans, _, err := queryVersion(buf, `\VarFileInfo\Translation`)
	if err != nil || len(trans) < 4 {
		return "", errors.New("no version translation table")
	}
	for i := 0; i+4 <= len(trans); i += 4 {
		lang := uint16(trans[i]) | uint16(trans[i+1])<<8
		cp := uint16(trans[i+2]) | uint16(trans[i+3])<<8
		sub := fmt.Sprintf(`\StringFileInfo\%04x%04x\%s`, lang, cp, key)
		b, _, err := queryVersion(buf, sub)
		if err != nil || len(b) < 2 {
			continue
		}
		u := make([]uint16, 0, len(b)/2)
		for j := 0; j+1 < len(b); j += 2 {
			c := uint16(b[j]) | uint16(b[j+1])<<8
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return windows.UTF16ToString(u), nil
	}
	return "", fmt.Errorf("version resource has no %s", key)
}

// queryVersion returns the bytes VerQueryValue points at inside a loaded
// version resource.
func queryVersion(buf []byte, sub string) ([]byte, uint32, error) {
	sp, err := windows.UTF16PtrFromString(sub)
	if err != nil {
		return nil, 0, err
	}
	var ptr unsafe.Pointer
	var n uint32
	ok, _, callErr := procVerQueryValueW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(sp)), uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 || ptr == nil {
		return nil, 0, callErr
	}
	return unsafe.Slice((*byte)(ptr), n), n, nil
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
