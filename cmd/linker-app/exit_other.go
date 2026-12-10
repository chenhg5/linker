//go:build !windows

package main

import "os"

// exitApp ends the process once the app has quit (see exit_windows.go).
func exitApp(code int) {
	if code != 0 {
		os.Exit(code)
	}
}
