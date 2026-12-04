//go:build windows

package helper

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Windows privileged Check/Start remain disabled by beforeConfig until M2.
func prepareConfig(config []byte, home, dir string, _ int) (preparedConfig, error) {
	b, err := Sanitize(config, home, dir)
	return preparedConfig{data: b}, err
}

func validateInputPath(p, home string) (string, error) {
	return validateWindowsInputPath(p, home, filepath.EvalSymlinks)
}

// resolve is injectable to prove lexical denials occur before any filesystem
// lookup, including looking up home. This is not handle/token authorization.
func validateWindowsInputPath(p, home string, resolve func(string) (string, error)) (string, error) {
	if p == "" {
		return p, nil
	}
	if err := validateWindowsPathSyntax(p); err != nil {
		return "", err
	}
	if err := validateWindowsPathSyntax(home); err != nil {
		return "", err
	}
	realHome, err := resolve(home)
	if err != nil {
		return "", err
	}
	real, err := resolve(p)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
		real = filepath.Clean(p)
	}
	rel, err := filepath.Rel(realHome, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("file is outside your home folder")
	}
	return p, nil
}
