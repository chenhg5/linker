package compile

import (
	"fmt"
	"testing"
)

func TestExternalTailscaleDNSCompilation(t *testing.T) {
	for _, tc := range []struct {
		name, server, extra string
		want                string
	}{
		{"udp", "udp://100.100.100.100:5353", "tun_preserve_tailscale: true\n", TypeTailscaleDNS},
		{"tcp", "tcp://100.100.100.100", "tun_preserve_tailscale: true\n", TypeTailscaleDNS},
		{"bare", "100.100.100.100", "tun_preserve_tailscale: true\n", TypeTailscaleDNS},
		{"disabled", "100.100.100.100", "", "udp"},
		{"public", "1.1.1.1", "tun_preserve_tailscale: true\n", "udp"},
		{"loopback", "udp://127.0.0.1:5353", "tun_preserve_tailscale: true\n", "udp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := build(t, base+tc.extra+fmt.Sprintf("dns:\n  direct: [1.1.1.1]\n  policy:\n    - {match: tail.test, server: '%s'}\n", tc.server), Options{})
			d := cfg["dns"].(map[string]any)
			s := d["servers"].([]any)[1].(map[string]any)
			if s["type"] != tc.want {
				t.Fatalf("server = %v", s)
			}
			if tc.want == TypeTailscaleDNS {
				r := d["rules"].([]any)[0].(map[string]any)
				if r["disable_cache"] != true || r["disable_optimistic_cache"] != true {
					t.Fatalf("policy cache = %v", r)
				}
				if tc.name == "udp" && (s["network"] != "udp" || s["server_port"] != float64(5353)) {
					t.Fatalf("port/protocol lost: %v", s)
				}
			}
			if d["disable_cache"] != nil {
				t.Fatal("a policy must not disable unrelated DNS caching")
			}
		})
	}
}

func TestExternalTailscaleDNSPrimaryAndMobile(t *testing.T) {
	cfg := build(t, base+"tun_preserve_tailscale: true\ndns:\n  direct: [100.100.100.100]\n  remote: [tcp://100.100.100.100]\n", Options{})
	d := cfg["dns"].(map[string]any)
	for _, server := range d["servers"].([]any) {
		s := server.(map[string]any)
		if s["type"] != TypeTailscaleDNS || s["detour"] != nil {
			t.Fatalf("Quad100 must not use a proxy detour: %v", s)
		}
	}
	if d["disable_cache"] != true {
		t.Fatal("primary Quad100 can bypass rules, so its cache must be disabled")
	}
	for _, platform := range []string{PlatformIOS, PlatformAndroid} {
		cfg := build(t, base+"tun_preserve_tailscale: true\ndns:\n  direct: [100.100.100.100]\n", Options{Platform: platform})
		s := cfg["dns"].(map[string]any)["servers"].([]any)[0].(map[string]any)
		if s["type"] != "udp" {
			t.Fatal("desktop external-client transport escaped to mobile")
		}
	}
}

func TestTailnetDirectPreservesRulePriority(t *testing.T) {
	cfg := build(t, base+`tun_preserve_tailscale: true
dns:
  direct: [1.1.1.1]
  policy: [{match: tail.test, server: udp://100.100.100.100}]
rules:
  - DOMAIN,blocked.tail.test,REJECT
  - DOMAIN-SUFFIX,tail.test,DIRECT
  - MATCH,Proxy
`, Options{Platform: PlatformDarwin})
	reject, specialized, direct := -1, -1, -1
	for i, r := range rules(cfg) {
		if r["action"] == "reject" && r["domain"] == "blocked.tail.test" {
			reject = i
		}
		if r["outbound"] == TagTailscaleDirect {
			specialized = i
		}
		if r["outbound"] == "DIRECT" && r["domain_suffix"] == "tail.test" {
			direct = i
		}
	}
	if reject < 0 || specialized <= reject || direct <= specialized {
		t.Fatalf("rule priority changed: reject=%d tailnet=%d direct=%d", reject, specialized, direct)
	}
	for _, extra := range []string{"", "tun: true\n"} {
		cfg := build(t, base+extra, Options{})
		for _, r := range rules(cfg) {
			if r["outbound"] == TagTailscaleDirect {
				t.Fatal("tailnet direct was not explicitly enabled")
			}
		}
	}
}
