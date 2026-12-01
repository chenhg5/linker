//go:build !darwin && !windows

package main

import "errors"

// installUpdate: Linux has no app release to install.
func installUpdate(string) error {
	return errors.New("updates install themselves on macOS and Windows")
}
