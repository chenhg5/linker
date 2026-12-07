//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/chenhg5/linker/internal/elevation"
	"golang.org/x/sys/windows"
)

// elevatedTUN is set in the copy launched with --elevated-tun: once the
// daemon is ready it turns enhanced mode on (saving the choice).
var elevatedTUN bool

// elevatedCommandArgs is what the elevated copy is told: who to wait for,
// which profile/API to use (UAC may not carry environment variables), and
// that the person asked for enhanced mode.
func elevatedCommandArgs(pid int, home, api string) []string {
	return elevation.CommandLine(pid, home, api)
}

// relaunchElevatedForTUN starts this executable with UAC. It returns after
// the new process was launched (not when it is ready); the caller quits so
// the new one can take the instance lock. UAC cancelled is ErrCancelled.
func relaunchElevatedForTUN(home, api string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(elevatedCommandArgs(os.Getpid(), home, api)))
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, args, dir, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return elevation.ErrCancelled
		}
		return fmt.Errorf("start Linker as administrator: %w", err)
	}
	return nil
}

// installHelper is Windows enhanced mode: there is no Helper service, so
// this asks for UAC and restarts the whole app elevated.
func installHelperWindows() error {
	home, err := appHome()
	if err != nil {
		return err
	}
	if err := relaunchElevatedForTUN(home, apiAddr()); err != nil {
		return err
	}
	go quitForUpdate()
	return elevation.ErrRestarting
}

// restartAsAdmin is the Home/tray action; it keeps the profile as it is.
func restartAsAdmin() error {
	home, err := appHome()
	if err != nil {
		return err
	}
	if err := relaunchElevatedForTUN(home, apiAddr()); err != nil {
		return err
	}
	go quitForUpdate()
	return nil
}

// applyElevatedArgs consumes the elevated copy's own arguments and applies
// their environment before appHome/apiAddr/the instance lock read it.
// Everything else is left for the normal startup path.
func applyElevatedArgs(args []string) ([]string, error) {
	rest, opts, err := elevation.ParseArgs(args)
	if err != nil {
		return nil, err
	}
	elevatedTUN = opts.Elevated
	if opts.Restarted != "" {
		os.Setenv(restartedEnv, opts.Restarted)
	}
	if opts.Home != "" {
		os.Setenv("LINKER_HOME", opts.Home)
	}
	if opts.API != "" {
		os.Setenv("LINKER_API_ADDR", opts.API)
	}
	return rest, nil
}
