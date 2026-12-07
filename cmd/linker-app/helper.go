package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/chenhg5/linker/internal/helper"
	"github.com/chenhg5/linker/internal/i18n"
)

// helperLabel is the Linker Helper this app uses: the preview has its own,
// so testing it never touches the official app's helper.
func helperLabel() string {
	if isPreview() {
		return helper.PreviewLabel
	}
	return helper.Label
}

// installHelper installs (or upgrades) the Linker Helper with the CLI
// shipped in the app bundle. macOS shows its own administrator password
// prompt; Linker never sees the password.
func installHelper() error {
	if runtime.GOOS == "windows" {
		// Windows enhanced mode runs in the app itself: ask for UAC and
		// restart elevated. No Helper service is installed.
		return installHelperWindows()
	}
	if runtime.GOOS == "linux" {
		return installHelperLinux()
	}
	if runtime.GOOS != "darwin" {
		return errors.New("enhanced mode's helper is available on macOS and Linux")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cli := filepath.Join(filepath.Dir(exe), "..", "Resources", "linker")
	if cli, err = filepath.Abs(cli); err != nil {
		return err
	}
	if _, err := os.Stat(cli); err != nil {
		return errors.New("the app bundle has no linker CLI to install the helper from")
	}
	cmd := fmt.Sprintf("%s helper install --label %s --owner-uid %d", shellQuote(cli), shellQuote(helperLabel()), os.Getuid())
	prompt := i18n.Pick(systemLang(),
		"Linker needs your password once to install its helper for enhanced mode.",
		"Linker 需要你的密码来安装增强模式的助手（只需一次）。",
		"Linker 需要你的密碼來安裝增強模式的輔助程式（只需要一次）。")
	script := fmt.Sprintf("do shell script %s with prompt %s with administrator privileges", appleString(cmd), appleString(prompt))
	out, err := exec.Command("/usr/bin/osascript", "-e", script).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "-128") {
			return errors.New("cancelled: the helper was not installed")
		}
		return fmt.Errorf("installing the helper: %s", msg)
	}
	return nil
}

// shellQuote quotes s for /bin/sh.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// appleString quotes s as an AppleScript string literal.
func appleString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
