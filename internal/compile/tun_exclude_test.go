package compile

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

func excluded(t *testing.T, yaml string, opt Options) []netip.Prefix {
	t.Helper()
	for _, in := range build(t, base+"tun: true\n"+yaml, opt)["inbounds"].([]any) {
		m := in.(map[string]any)
		if m["type"] != "tun" {
			continue
		}
		var out []netip.Prefix
		ex, _ := m["route_exclude_address"].([]any)
		for _, e := range ex {
			out = append(out, netip.MustParsePrefix(e.(string)))
		}
		return out
	}
	t.Fatal("no TUN")
	return nil
}

func TestTUNExcludeAddress(t *testing.T) {
	has := func(ps []netip.Prefix, addr string) bool {
		a := netip.MustParseAddr(addr)
		return slices.ContainsFunc(ps, func(p netip.Prefix) bool { return p.Contains(a) })
	}
	all := excluded(t, "tun_exclude_address: [10.20.3.4/16, 203.0.113.7, 'fd12::/16']\n", Options{})
	if got := []string{all[0].String(), all[1].String(), all[2].String()}; len(all) != 3 || !slices.Equal(got, []string{"10.20.0.0/16", "203.0.113.7/32", "fd12::/16"}) {
		t.Errorf("got %v", all)
	}
	if v4 := excluded(t, "tun_exclude_address: [10.20.0.0/16, 'fd12::/16']\n", Options{TUNIPv4Only: true}); len(v4) != 1 {
		t.Errorf("a TUN without IPv6: %v", v4)
	}
	// Linker's own addresses stay in, whatever range holds them.
	wide := excluded(t, "tun_exclude_address: [172.16.0.0/12, 198.0.0.0/8, 'fc00::/7']\n", Options{})
	for _, a := range []string{core.TUNIPv4Address, "172.19.0.2", "198.18.5.5", "198.19.255.255", core.TUNIPv6Address, "fc00::5"} {
		if has(wide, a) {
			t.Errorf("%s left out of the TUN", a)
		}
	}
	for _, a := range []string{"172.16.0.1", "172.19.0.4", "172.31.255.255", "198.51.100.1", "fd12::1"} {
		if !has(wide, a) {
			t.Errorf("%s still goes into the TUN", a)
		}
	}
	// With Tailscale left alone, both apply.
	both := excluded(t, "tun_preserve_tailscale: true\ntun_exclude_address: [10.20.0.0/16]\n", Options{})
	if !has(both, "100.100.1.1") || !has(both, "10.20.1.1") || len(both) != 3 {
		t.Errorf("with Tailscale: %v", both)
	}
}

func TestTUNExcludeAddressRefusedOrWarned(t *testing.T) {
	for _, bad := range []string{"0.0.0.0/0", "::/0", "example.com", "10.20.*"} {
		if _, err := singBox(t, base+"tun: true\ntun_exclude_address: ['"+bad+"']\n"); err == nil || !strings.Contains(err.Error(), "tun_exclude_address") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	for _, c := range []struct {
		list string
		warn bool
	}{{"10.20.0.0/16", false}, {"203.0.113.0/24", true}} {
		res, err := singBox(t, base+"tun: true\ntun_kill_switch: true\ntun_exclude_address: ["+c.list+"]\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(strings.Join(res.Warnings, "\n"), "kill switch blocks"); got != c.warn {
			t.Errorf("%s with the kill switch: %v", c.list, res.Warnings)
		}
	}
}

func singBox(t *testing.T, yaml string) (*Result, error) {
	t.Helper()
	p, err := profile.Parse([]byte(yaml))
	if err != nil {
		return nil, err
	}
	r, err := p.Resolve(nil)
	if err != nil {
		return nil, err
	}
	return SingBox(r, Options{})
}
