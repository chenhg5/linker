package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/chenhg5/linker/internal/update"
	"github.com/chenhg5/linker/internal/wininstall"
)

// ensureInstalled gives the Windows app its fixed install location
// (%LOCALAPPDATA%\Programs\Linker\Linker.exe) with its Start menu
// shortcut and uninstall entry, and returns the installed executable to
// continue as when this process runs from somewhere else (#294). The
// preview build keeps to its own folder and is never installed.
func ensureInstalled(exe, home string, preview bool) (string, error) {
	if preview {
		return "", nil
	}
	return wininstall.EnsureInstalled(exe, home)
}

// startInstalled starts the installed Linker with this process's
// arguments, detached, so this one can quit.
func startInstalled(exe string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Dir = filepath.Dir(exe)
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// dispatchFinishUpdate runs a downloaded update's finishing role
// (update.FinishWindows), which installUpdate starts: before anything reads
// the home, the instance lock or Wails.
func dispatchFinishUpdate(args []string) (bool, error) {
	if !update.IsFinishArgs(args) {
		return false, nil
	}
	return true, update.FinishWindows(args)
}

// dispatchUninstall runs `--uninstall`, the command the uninstall entry
// starts: it removes the installation and exits without a window or the
// daemon. The preview build is not an installed app and ignores it.
func dispatchUninstall(args []string) (bool, error) {
	if isPreview() || !wininstall.IsUninstallArgs(args) {
		return false, nil
	}
	home, err := appHome()
	if err != nil {
		nativeAlert(appName(), err.Error())
		return true, err
	}
	exe, err := os.Executable()
	if err != nil {
		nativeAlert(appName(), err.Error())
		return true, err
	}
	if err := uninstallApp(exe, home); err != nil {
		log.Printf("uninstall: %v", err)
		nativeAlert(appName(), err.Error())
		return true, err
	}
	return true, nil
}
