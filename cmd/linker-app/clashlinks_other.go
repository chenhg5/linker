//go:build !windows && !linux && !(darwin && cgo)

package main

import "errors"

func clashHandlerSupported() bool { return false }

func clashHandlerTakeOver() (string, error) {
	return "", errors.New("this build cannot open clash:// links")
}

func clashHandlerRestore(string) error { return nil }
