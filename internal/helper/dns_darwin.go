package helper

import "os/exec"

// flushDNS empties macOS's DNS cache (the helper runs as root).
func flushDNS() {
	_ = exec.Command("/usr/bin/dscacheutil", "-flushcache").Run()
	_ = exec.Command("/usr/bin/killall", "-HUP", "mDNSResponder").Run()
}
