package singbox

import (
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
)

type deviceRule struct {
	adapter.Rule
	first  bool
	lookup func(netip.Addr) (string, bool)
}

// Bind the MAC at the first rule evaluation, before any MAC rule or traffic
// tracker consumes it. In particular Windows has no sing-box neighbor resolver.
// Read the OS cache at connection time rather than installing stale IP rules.
func (r *deviceRule) Match(md *adapter.InboundContext) bool {
	if r.first {
		md.SourceMACAddress = nil // discard inferred/EUI64/old resolver identity
		if mac, ok := r.lookup(md.Source.Addr); ok {
			md.SourceMACAddress, _ = net.ParseMAC(mac)
		}
	}
	return r.Rule.Match(md)
}

// Router.Rules is the backing rule slice in the pinned sing-box version.
// Install wrappers before Start exposes any listener; lifecycle and actions
// delegate to the original rule. A regression test must guard this on upgrades.
func bindDeviceIdentity(rules []adapter.Rule, lookup func(netip.Addr) (string, bool)) {
	if len(rules) > 0 {
		rules[0] = &deviceRule{Rule: rules[0], first: true, lookup: lookup}
	}
}

var _ adapter.Rule = (*deviceRule)(nil)
