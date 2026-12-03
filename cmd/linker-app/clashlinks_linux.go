package main

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// linuxDesktopID is the .desktop file the packages install
// (scripts/linux-package.sh). It does not list x-scheme-handler/clash: that
// would offer Linker for clash:// links even with the takeover off.
const linuxDesktopID = "dev.linker.app.desktop"

const clashMime = "x-scheme-handler/clash"

// clashHandlerSupported: xdg-mime is there and the .desktop file is
// installed (an AppImage that was not integrated has none).
func clashHandlerSupported() bool {
	if _, err := exec.LookPath("xdg-mime"); err != nil {
		return false
	}
	dirs := []string{dataHome()}
	for _, d := range strings.Split(envOr("XDG_DATA_DIRS", "/usr/local/share:/usr/share"), ":") {
		dirs = append(dirs, d)
	}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "applications", linuxDesktopID)); err == nil {
			return true
		}
	}
	return false
}

func clashHandlerTakeOver() (string, error) {
	out, _ := exec.Command("xdg-mime", "query", "default", clashMime).Output()
	prev := strings.TrimSpace(string(out))
	if prev == linuxDesktopID {
		prev = ""
	}
	if err := exec.Command("xdg-mime", "default", linuxDesktopID, clashMime).Run(); err != nil {
		return "", errors.New("xdg-mime could not set the handler")
	}
	return prev, nil
}

// clashHandlerRestore puts back the handler that was there, or removes
// Linker's default (xdg-mime cannot unset one: the line is dropped from
// mimeapps.list).
func clashHandlerRestore(prev string) error {
	if prev != "" {
		return exec.Command("xdg-mime", "default", prev, clashMime).Run()
	}
	path := filepath.Join(envOr("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), ".config")), "mimeapps.list")
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	var kept []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(strings.TrimSpace(line), clashMime+"=") && strings.Contains(line, linuxDesktopID) {
			continue
		}
		kept = append(kept, line)
	}
	f.Close()
	return os.WriteFile(path, []byte(strings.Join(kept, "\n")+"\n"), 0o644)
}

func dataHome() string {
	return envOr("XDG_DATA_HOME", filepath.Join(os.Getenv("HOME"), ".local", "share"))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
