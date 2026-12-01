package cli

import (
	"os"
	"path/filepath"

	"github.com/chenhg5/linker/internal/daemon"
	"github.com/chenhg5/linker/internal/helper"
)

// Flavor is set at build time for the CLI shipped in Linker Preview.
// A different command name alone must not leave it targeting the real app.
var Flavor string

func defaultHome() (string, error) {
	if Flavor != "preview" || os.Getenv("LINKER_HOME") != "" {
		return daemon.DefaultHome()
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "linker-preview"), nil
}

func defaultHelperLabel() string {
	if Flavor == "preview" {
		return helper.PreviewLabel
	}
	return helper.Label
}

func defaultAPIAddr() string {
	if Flavor == "preview" {
		return "127.0.0.1:9098"
	}
	return "127.0.0.1:9097"
}
