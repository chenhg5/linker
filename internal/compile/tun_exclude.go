package compile

import (
	"net/netip"
	"slices"

	"go4.org/netipx"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/killswitch"
)

// excludeFromTUN adds the profile's tun_exclude_address to the addresses
// that stay out of the TUN's routes. Linker's own ranges stay in: the
// interface's addresses, where apps send their DNS queries, and the fake
// IPs, which lead nowhere else (172.16.0.0/12 holds the first).
func (c *compiler) excludeFromTUN(tun obj) error {
	ranges, err := c.r.TUNExcluded()
	if err != nil || len(ranges) == 0 {
		return err
	}
	var b netipx.IPSetBuilder
	for _, r := range ranges {
		if r.Addr().Is4() || !c.opt.TUNIPv4Only {
			b.AddPrefix(r)
		}
	}
	for _, own := range []string{core.TUNIPv4Address + "/30", core.TUNIPv6Address + "/126", FakeIPv4, FakeIPv6} {
		b.RemovePrefix(netip.MustParsePrefix(own).Masked())
	}
	set, err := b.IPSet()
	if err != nil {
		return err
	}
	ex, _ := tun["route_exclude_address"].([]string)
	for _, p := range set.Prefixes() {
		if !slices.Contains(ex, p.String()) {
			ex = append(ex, p.String())
		}
	}
	if len(ex) > 0 {
		tun["route_exclude_address"] = ex
	}
	if c.r.TUNKillSwitch {
		// The kill switch's firewall knows only the local network.
		for _, l := range slices.Concat(killswitch.LocalV4, killswitch.LocalV6) {
			b.RemovePrefix(netip.MustParsePrefix(l))
		}
		if rest, err := b.IPSet(); err == nil && len(rest.Prefixes()) > 0 {
			c.warn("tun_exclude_address: the kill switch blocks the excluded addresses outside the local network (%s ...)", rest.Prefixes()[0])
		}
	}
	return nil
}
