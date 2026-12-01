//go:build !darwin

package helper

// flushDNS: Linux resolvers (systemd-resolved, nscd) differ; nothing yet.
func flushDNS() {}
