package sysproxy

import (
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Bypass lists hosts that never go through the system proxy. The person's
// own entries (the profile's system_proxy_bypass) come after it.
var Bypass = []string{"localhost", "127.0.0.1", "::1", "*.local", "10.*", "172.16.*", "192.168.*", "<local>"}

// withBypass is Bypass and then the entries of extra that are not in it. An
// entry ValidBypass refuses is left out: some systems would read it as two
// entries, or as an option.
func withBypass(extra []string) []string {
	out := slices.Clone(Bypass)
	for _, e := range extra {
		if ValidBypass(e) && !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

// ValidBypass: e is a host name (example.com, or *.example.com for what is
// below it), an IP address, an IPv4 address with a * for its last part or
// parts (10.20.*), or an address range (10.20.0.0/16). A * alone, or a
// range of every address, would turn the proxy off for everything.
func ValidBypass(e string) bool {
	if a, err := netip.ParseAddr(e); err == nil {
		return a.Zone() == ""
	}
	if p, err := netip.ParsePrefix(e); err == nil {
		return p.Bits() > 0
	}
	if v, ok := strings.CutSuffix(e, ".*"); ok {
		parts := strings.Split(v, ".")
		for _, p := range parts {
			if n, err := strconv.ParseUint(p, 10, 8); err != nil || strconv.FormatUint(n, 10) != p {
				return false
			}
		}
		return len(parts) <= 3
	}
	labels := strings.Split(strings.TrimPrefix(e, "*."), ".")
	for _, l := range labels {
		if l == "" || len(l) > 63 || strings.HasPrefix(l, "-") {
			return false
		}
		for _, r := range l {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
				return false
			}
		}
	}
	// 10.20 or 300.1.1.1 is a mistyped address, not a name.
	return len(e) <= 253 && strings.Trim(labels[len(labels)-1], "0123456789") != ""
}

// windowsOverride is bypass as Windows' ProxyOverride value: entries joined
// with ";", and IPv6 addresses in brackets. WinHTTP refuses a list with a
// bare "::1" (WinHttpOpen fails with ERROR_INVALID_PARAMETER), which
// stops Windows from fetching certificate revocation lists (#508);
// "[::1]" is accepted, and WinINet and browsers read it too. Windows knows
// no address ranges: an IPv4 one becomes the 10.20.* entries that cover it,
// an IPv6 one is left out.
func windowsOverride(bypass []string) string {
	var out []string
	for _, b := range bypass {
		if p, err := netip.ParsePrefix(b); err == nil {
			out = append(out, wildcards(p)...)
			continue
		}
		if a, err := netip.ParseAddr(b); err == nil && a.Is6() {
			b = "[" + b + "]"
		}
		out = append(out, b)
	}
	return strings.Join(out, ";")
}

// wildcards are the entries that cover exactly the IPv4 range p: at most
// 128, since a range ends within one part of the address.
func wildcards(p netip.Prefix) []string {
	p = p.Masked()
	if !p.Addr().Is4() || p.Bits() == 0 {
		return nil
	}
	a, last := p.Addr().As4(), (p.Bits()-1)/8 // the part the range ends in
	var out []string
	for i := range 1 << (8*(last+1) - p.Bits()) {
		e := ""
		for _, v := range a[:last] {
			e += fmt.Sprintf("%d.", v)
		}
		e += strconv.Itoa(int(a[last]) + i)
		if last < 3 {
			e += ".*"
		}
		out = append(out, e)
	}
	return out
}
