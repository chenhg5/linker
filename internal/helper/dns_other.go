//go:build !darwin

package helper

// On Linux the TUN interface sees DNS queries as they are (resolvers
// differ too much to manage here): nothing to do.
func flushDNS()                   {}
func pointDNSAt(dir, addr string) {}
func restoreDNS(dir string)       {}
