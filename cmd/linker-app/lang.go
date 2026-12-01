package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// prefersChinese reports whether the user's first preferred language is
// Chinese (macOS AppleLanguages, else LANG / LC_ALL).
func prefersChinese() bool {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			// ( "zh-Hans-CN", "en-US" )
			for _, line := range strings.Split(string(out), "\n") {
				l := strings.Trim(strings.TrimSpace(line), `",()`)
				if l != "" {
					return strings.HasPrefix(strings.ToLower(l), "zh")
				}
			}
		}
	}
	for _, k := range []string{"LC_ALL", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return strings.HasPrefix(strings.ToLower(v), "zh")
		}
	}
	return false
}
