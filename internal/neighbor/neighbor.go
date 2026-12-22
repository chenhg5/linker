// Package neighbor reads existing OS neighbor caches. It never resolves an
// address, sends packets, changes entries, or guesses identity from an IP.
package neighbor

import (
	"net"
	"net/netip"
)

type Entry struct {
	IP        netip.Addr
	MAC       string
	Interface int
}

func MAC(raw string) (string, bool) {
	hw, err := net.ParseMAC(raw)
	if err != nil || len(hw) != 6 || hw[0]&1 != 0 || hw.String() == "00:00:00:00:00:00" {
		return "", false
	}
	return hw.String(), true
}

// Index deliberately drops ambiguous addresses (e.g. overlapping networks).
// Errors and deleted entries must not retain a previous successful snapshot.
func Index(entries []Entry) map[netip.Addr]string {
	out := make(map[netip.Addr]string)
	conflicts := make(map[netip.Addr]bool)
	for _, e := range entries {
		ip := e.IP.Unmap().WithZone("")
		mac, ok := MAC(e.MAC)
		if !ip.IsGlobalUnicast() || ip.IsLoopback() || conflicts[ip] {
			continue
		}
		if !ok {
			delete(out, ip)
			conflicts[ip] = true
			continue
		}
		if previous, found := out[ip]; found && previous != mac {
			delete(out, ip)
			conflicts[ip] = true
			continue
		}
		out[ip] = mac
	}
	return out
}

func Snapshot() (map[netip.Addr]string, error) {
	entries, err := Read()
	if err != nil {
		return nil, err
	}
	return Index(entries), nil
}

func Lookup(ip netip.Addr) (string, bool) {
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsLoopback() {
		return "", false
	}
	entries, err := Snapshot()
	if err != nil {
		return "", false
	}
	mac, ok := entries[ip.Unmap().WithZone("")]
	return mac, ok
}
