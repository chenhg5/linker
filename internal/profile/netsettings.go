package profile

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/chenhg5/linker/internal/sysproxy"
)

// Enhanced-mode stacks (TUNStack).
const (
	TUNStackSystem = "system"
	TUNStackGVisor = "gvisor"
	TUNStackMixed  = "mixed"
)

// TUNStacks are the allowed TUNStack values.
var TUNStacks = []string{TUNStackSystem, TUNStackGVisor, TUNStackMixed}

// TUN MTU limits: IPv6's minimum to sing-box's default.
const (
	MinTUNMTU = 1280
	MaxTUNMTU = 9000
)

// NetworkError is an advanced network setting out of bounds: Field is its
// profile key and Args its values (the daemon names the reason code).
type NetworkError struct {
	Field string
	Args  map[string]string
	msg   string
}

func (e *NetworkError) Error() string { return e.msg }

// CheckNetwork checks the advanced network settings.
func (p *Profile) CheckNetwork() *NetworkError {
	if p.TUNStack != "" {
		ok := false
		for _, s := range TUNStacks {
			ok = ok || s == p.TUNStack
		}
		if !ok {
			return &NetworkError{Field: "tun_stack", Args: map[string]string{"value": p.TUNStack},
				msg: fmt.Sprintf("tun_stack %q: want system, gvisor or mixed", p.TUNStack)}
		}
	}
	if p.TUNMTU != 0 && (p.TUNMTU < MinTUNMTU || p.TUNMTU > MaxTUNMTU) {
		return &NetworkError{Field: "tun_mtu",
			Args: map[string]string{"value": fmt.Sprint(p.TUNMTU), "min": fmt.Sprint(MinTUNMTU), "max": fmt.Sprint(MaxTUNMTU)},
			msg:  fmt.Sprintf("tun_mtu %d: want %d to %d", p.TUNMTU, MinTUNMTU, MaxTUNMTU)}
	}
	if len(p.FakeIPFilter) > MaxFakeIPFilter {
		return &NetworkError{Field: "fake_ip_filter", Args: map[string]string{"count": fmt.Sprint(len(p.FakeIPFilter)), "max": fmt.Sprint(MaxFakeIPFilter)},
			msg: fmt.Sprintf("fake_ip_filter has %d entries; at most %d", len(p.FakeIPFilter), MaxFakeIPFilter)}
	}
	ruleSets := map[string]bool{}
	for _, rs := range p.RuleSets {
		ruleSets[rs.Name] = true
	}
	for _, e := range p.FakeIPFilter {
		f, ok := ParseFakeIPFilter(e)
		if !ok {
			return &NetworkError{Field: "fake_ip_filter", Args: map[string]string{"entry": e},
				msg: fmt.Sprintf("fake_ip_filter %q: want example.com, +.example.com, .example.com, *.example.com, geosite:<category> or rule-set:<name>", e)}
		}
		if f.Kind == FakeIPFilterRuleSet && !ruleSets[f.Value] {
			return &NetworkError{Field: "fake_ip_filter", Args: map[string]string{"entry": e, "name": f.Value},
				msg: fmt.Sprintf("fake_ip_filter %q: the profile has no rule set %q", e, f.Value)}
		}
	}
	for _, l := range []struct {
		field, want string
		list        []string
		ok          func(string) bool
	}{
		{"tun_exclude_address", "an address range such as 10.20.0.0/16, or an address", p.TUNExcludeAddress, func(e string) bool { _, ok := parseExcluded(e); return ok }},
		{"system_proxy_bypass", "example.com, *.example.com, an address, 10.20.* or a range such as 10.20.0.0/16", p.SystemProxyBypass, sysproxy.ValidBypass},
	} {
		if n := len(l.list); n > MaxBypassEntries {
			return &NetworkError{Field: l.field, Args: map[string]string{"count": fmt.Sprint(n), "max": fmt.Sprint(MaxBypassEntries)},
				msg: fmt.Sprintf("%s has %d entries; at most %d", l.field, n, MaxBypassEntries)}
		}
		for _, e := range l.list {
			if !l.ok(e) {
				return &NetworkError{Field: l.field, Args: map[string]string{"entry": e}, msg: fmt.Sprintf("%s %q: want %s", l.field, e, l.want)}
			}
		}
	}
	return nil
}

// MaxBypassEntries is the most entries tun_exclude_address and
// system_proxy_bypass take each.
const MaxBypassEntries = 200

// parseExcluded reads an entry of TUNExcludeAddress. A range of every
// address is refused: enhanced mode would take nothing.
func parseExcluded(e string) (netip.Prefix, bool) {
	if a, err := netip.ParseAddr(e); err == nil && a.Zone() == "" {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), true
	}
	p, err := netip.ParsePrefix(e)
	return p.Masked(), err == nil && p.Bits() > 0 && !p.Addr().Is4In6()
}

// TUNExcluded is TUNExcludeAddress as ranges.
func (p *Profile) TUNExcluded() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, e := range p.TUNExcludeAddress {
		r, ok := parseExcluded(e)
		if !ok {
			return nil, fmt.Errorf("tun_exclude_address %q: want an address range such as 10.20.0.0/16, or an address", e)
		}
		out = append(out, r)
	}
	return out, nil
}

// MaxFakeIPFilter is the most fake_ip_filter entries a profile takes.
const MaxFakeIPFilter = 500

// Fake IP filter entry kinds.
const (
	FakeIPFilterExact   = "exact"    // example.com
	FakeIPFilterSuffix  = "suffix"   // +.example.com: the name and its subdomains
	FakeIPFilterSub     = "sub"      // .example.com: its subdomains only, not the name
	FakeIPFilterOne     = "one"      // *.example.com: one label below
	FakeIPFilterGeoSite = "geosite"  // geosite:<category>
	FakeIPFilterRuleSet = "rule-set" // rule-set:<name>
)

// FakeIPFilterEntry is one parsed fake_ip_filter entry.
type FakeIPFilterEntry struct {
	Kind, Value string
}

// ParseFakeIPFilter parses one entry in Clash's syntax (case does not
// matter for names and prefixes); ok is false for anything else.
func ParseFakeIPFilter(e string) (FakeIPFilterEntry, bool) {
	e = strings.TrimSpace(e)
	if k, v, ok := strings.Cut(e, ":"); ok {
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "geosite":
			v = strings.ToLower(v)
			return FakeIPFilterEntry{FakeIPFilterGeoSite, v}, v != "" && validDomain(v)
		case "rule-set", "ruleset":
			return FakeIPFilterEntry{FakeIPFilterRuleSet, v}, v != ""
		}
		return FakeIPFilterEntry{}, false
	}
	e = strings.ToLower(e)
	kind := FakeIPFilterExact
	switch {
	case strings.HasPrefix(e, "+."):
		kind, e = FakeIPFilterSuffix, e[2:]
	case strings.HasPrefix(e, "*."):
		kind, e = FakeIPFilterOne, e[2:]
	case strings.HasPrefix(e, "."):
		kind, e = FakeIPFilterSub, e[1:]
	}
	return FakeIPFilterEntry{kind, e}, validDomain(e)
}

// IPv6Off: IPv6 is turned off (ipv6: false).
func (p *Profile) IPv6Off() bool { return p.IPv6 != nil && !*p.IPv6 }
