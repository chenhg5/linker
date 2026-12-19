// Package wininstall gives the Windows desktop app a fixed installation:
// Linker.exe under %LOCALAPPDATA%\Programs\Linker, a Start menu shortcut,
// an uninstall entry and in-place updates that clean up downloaded
// executables in %APPDATA%\linker\updates (#294). The paths and the pure
// parts live here so they can be tested on every system; the writing lives
// in install_windows.go.
package wininstall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// AppName is the installed program's name: the install folder, the Start
// menu shortcut and the uninstall entry use it.
const AppName = "Linker"

// ExeName is the installed executable's name. It never carries a version,
// so shortcuts, the login item and other programs can point at it and keep
// working across updates.
const ExeName = "Linker.exe"

// Layout is where the Windows app lives. The folders are inputs (the
// Windows known folders and the user's home) so tests can supply their
// own.
type Layout struct {
	LocalAppData string // %LOCALAPPDATA%
	AppData      string // %APPDATA%
	UserHome     string // the user's home (%USERPROFILE%)
	Home         string // Linker's data folder (%APPDATA%\linker, or --home)

	// UninstallKeyPath is the HKCU key of the uninstall entry; empty means
	// the usual one for AppName.
	UninstallKeyPath string

	// noLogin keeps tests from touching the user's login item.
	noLogin bool
}

// DefaultLayout is the layout of the user running the app, whose data
// folder is home.
func DefaultLayout(home string) Layout {
	return NewLayout(getenv("LOCALAPPDATA"), getenv("APPDATA"), userHomeDir(), home)
}

// NewLayout builds a layout from its folders.
func NewLayout(localAppData, appData, userHome, home string) Layout {
	return Layout{LocalAppData: localAppData, AppData: appData, UserHome: userHome, Home: home}
}

func getenv(key string) string { return os.Getenv(key) }

func userHomeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// Valid reports whether the layout has the folders the install needs.
func (l Layout) Valid() bool {
	return l.LocalAppData != "" && l.AppData != "" && l.UserHome != "" && l.Home != ""
}

// InstallDir is the fixed installation folder:
// %LOCALAPPDATA%\Programs\Linker.
func (l Layout) InstallDir() string {
	return filepath.Join(l.LocalAppData, "Programs", AppName)
}

// InstallExe is the installed executable: %LOCALAPPDATA%\Programs\Linker\Linker.exe.
func (l Layout) InstallExe() string {
	return filepath.Join(l.InstallDir(), ExeName)
}

// UpdatesDir is where the daemon downloads release executables before
// installing them: <home>\updates.
func (l Layout) UpdatesDir() string {
	return filepath.Join(l.Home, "updates")
}

// StartMenuShortcut is the Start menu entry:
// %APPDATA%\Microsoft\Windows\Start Menu\Programs\Linker.lnk.
func (l Layout) StartMenuShortcut() string {
	return filepath.Join(l.AppData, "Microsoft", "Windows", "Start Menu", "Programs", AppName+".lnk")
}

// UninstallKey is the HKCU key Windows' "Apps & features" reads Linker's
// uninstall entry from.
func (l Layout) UninstallKey() string {
	if l.UninstallKeyPath != "" {
		return l.UninstallKeyPath
	}
	return `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + AppName
}

// CLIShim is where tools and agents look for the `linker` CLI on Windows
// (internal/daemon.linkerCLI looks there too): ~/.local/bin/linker.exe.
// The path stays the same whatever version or install folder the app is
// at.
func (l Layout) CLIShim() string {
	return filepath.Join(l.UserHome, ".local", "bin", "linker.exe")
}

// SamePath reports whether a and b name the same file: on Windows paths
// compare without case, since the file system does.
func SamePath(a, b string) bool {
	return samePath(a, b, runtime.GOOS == "windows")
}

// samePath is SamePath with case sensitivity chosen by the caller.
func samePath(a, b string, fold bool) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if fold {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// OnWindows reports whether this build runs on Windows. The writing side of
// the install only exists there.
func OnWindows() bool { return runtime.GOOS == "windows" }

// containsArg reports whether the argument list contains arg.
func containsArg(args []string, arg string) bool {
	for _, a := range args {
		if a == arg {
			return true
		}
	}
	return false
}

// IsUninstallArgs reports whether the command line asks the app to remove
// its installation (`Linker.exe --uninstall`, what the uninstall entry
// runs).
func IsUninstallArgs(args []string) bool { return containsArg(args, "--uninstall") }
