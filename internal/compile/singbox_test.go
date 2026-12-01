package compile

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/profile"
)

func build(t *testing.T, y string, opt Options) map[string]any {
	t.Helper()
	p, err := profile.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := SingBox(r, opt)
	if err != nil {
		t.Fatal(err)
	}
	// Round-trip through JSON so assertions see what sing-box will see.
	var m map[string]any
	if err := json.Unmarshal(res.JSON(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

const base = `
proxies:
  - uri: "trojan://pw@hk.example.com:443#HK"
groups:
  - {name: Proxy, type: select, proxies: [HK, DIRECT]}
`

func rules(m map[string]any) []map[string]any {
	var out []map[string]any
	for _, r := range m["route"].(map[string]any)["rules"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func TestResolveInsertedBeforeFirstIPRule(t *testing.T) {
	m := build(t, base+`rules:
  - DOMAIN-SUFFIX,a.com,Proxy
  - IP-CIDR,1.0.0.0/8,DIRECT,no-resolve
  - GEOIP,cn,DIRECT
  - IP-CIDR,2.0.0.0/8,Proxy
  - MATCH,Proxy
`, Options{})
	rs := rules(m)
	var actions []string
	for _, r := range rs {
		actions = append(actions, r["action"].(string))
	}
	got := strings.Join(actions, ",")
	want := "sniff,hijack-dns,route,route,resolve,route,route"
	if got != want {
		t.Fatalf("actions = %s, want %s", got, want)
	}
	if m["route"].(map[string]any)["final"] != "Proxy" {
		t.Fatal("final should be Proxy")
	}
}

func TestRejectAndFinalReject(t *testing.T) {
	m := build(t, base+`rules:
  - DOMAIN,ads.example.com,REJECT
  - MATCH,REJECT
`, Options{})
	rs := rules(m)
	if rs[2]["action"] != "reject" || rs[3]["action"] != "reject" {
		t.Fatalf("rules = %v", rs)
	}
	if m["route"].(map[string]any)["final"] != "DIRECT" {
		t.Fatal("final reject must compile to a trailing reject rule")
	}
}

func TestBrowserInboundOnlyWithInUserRules(t *testing.T) {
	m := build(t, base+"rules: [\"MATCH,Proxy\"]\n", Options{})
	if n := len(m["inbounds"].([]any)); n != 1 {
		t.Fatalf("inbounds = %d", n)
	}
	m = build(t, base+"rules: [\"IN-USER,work,Proxy\", \"IN-USER,home,DIRECT\", \"MATCH,DIRECT\"]\n", Options{})
	ins := m["inbounds"].([]any)
	if len(ins) != 2 {
		t.Fatalf("inbounds = %d", len(ins))
	}
	users := ins[1].(map[string]any)["users"].([]any)
	if len(users) != 2 {
		t.Fatalf("users = %v", users)
	}
}

func TestSelectedDefault(t *testing.T) {
	m := build(t, base+"rules: [\"MATCH,Proxy\"]\n", Options{Selected: map[string]string{"Proxy": "DIRECT"}})
	for _, o := range m["outbounds"].([]any) {
		ob := o.(map[string]any)
		if ob["tag"] == "Proxy" && ob["default"] != "DIRECT" {
			t.Fatalf("selector = %v", ob)
		}
	}
	// A stale selection (member no longer exists) is ignored.
	m = build(t, base+"rules: [\"MATCH,Proxy\"]\n", Options{Selected: map[string]string{"Proxy": "Gone"}})
	for _, o := range m["outbounds"].([]any) {
		ob := o.(map[string]any)
		if ob["tag"] == "Proxy" && ob["default"] != nil {
			t.Fatalf("stale default kept: %v", ob)
		}
	}
}

func TestDNSRemoteDetourAndDirectRules(t *testing.T) {
	m := build(t, base+`dns: {remote: ["https://dns.google/dns-query"], direct: ["223.5.5.5"]}
rules:
  - DOMAIN-SUFFIX,cn,DIRECT
  - MATCH,Proxy
`, Options{})
	dns := m["dns"].(map[string]any)
	servers := dns["servers"].([]any)
	remote := servers[1].(map[string]any)
	if remote["detour"] != "Proxy" || remote["domain_resolver"] != TagDNSDirect || remote["type"] != "https" {
		t.Fatalf("remote dns = %v", remote)
	}
	if dns["rules"].([]any)[0].(map[string]any)["domain_suffix"] != "cn" {
		t.Fatalf("dns rules = %v", dns["rules"])
	}
}

func TestModes(t *testing.T) {
	m := build(t, "mode: global\n"+base+"rules: [\"MATCH,DIRECT\"]\n", Options{})
	if m["route"].(map[string]any)["final"] != "Proxy" {
		t.Fatal("global mode should send everything to the first group")
	}
	m = build(t, "mode: direct\n"+base+"rules: [\"MATCH,Proxy\"]\n", Options{})
	if m["route"].(map[string]any)["final"] != "DIRECT" {
		t.Fatal("direct mode should end at DIRECT")
	}
	if len(m["dns"].(map[string]any)["servers"].([]any)) != 1 {
		t.Fatal("direct mode should not use remote DNS")
	}
}

func TestFallbackWarns(t *testing.T) {
	p, err := profile.Parse([]byte("proxies: [{uri: \"trojan://pw@hk.example.com:443#HK\"}]\ngroups: [{name: F, type: fallback, proxies: [HK]}]\nrules: [\"MATCH,F\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := SingBox(r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 {
		t.Fatalf("warnings = %v", res.Warnings)
	}
}

func TestDNSServerForms(t *testing.T) {
	cases := map[string]string{
		"system":                     "local",
		"1.1.1.1":                    "udp",
		"tls://1.1.1.1":              "tls",
		"https://1.1.1.1/dns-query":  "https",
		"quic://dns.adguard-dns.com": "quic",
		"h3://dns.google/dns-query":  "h3",
		"tcp://8.8.8.8:5353":         "tcp",
	}
	for in, typ := range cases {
		s, err := dnsServer("t", in)
		if err != nil || s["type"] != typ {
			t.Errorf("%s: %v %v", in, s, err)
		}
	}
	if _, err := dnsServer("t", "sdns://abc"); err == nil {
		t.Error("expected error for unsupported scheme")
	}
}

func TestTailscaleBypassIsExplicitAndTUNScoped(t *testing.T) {
	for _, mode := range []string{"rule", "global", "direct"} {
		m := build(t, base+"tun: true\ntun_preserve_tailscale: true\nmode: "+mode+"\nrules:\n  - MATCH,Proxy\n", Options{})
		found := false
		for _, v := range m["inbounds"].([]any) {
			in := v.(map[string]any)
			if in["type"] == "tun" {
				if !strings.Contains(fmt.Sprint(in["route_exclude_address"]), "100.64.0.0/10") {
					t.Fatal(in)
				}
				found = true
			}
		}
		if !found {
			t.Fatal("missing TUN")
		}
		matched := false
		for _, r := range rules(m) {
			if _, ok := r["process_name"]; ok {
				if r["inbound"] != "tun-in" || r["outbound"] != "DIRECT" {
					t.Fatal(r)
				}
				matched = true
			}
		}
		if !matched {
			t.Fatal("no Tailscale underlay bypass")
		}
	}
	for _, extra := range []string{"tun: true\n", "tun_preserve_tailscale: true\n"} {
		m := build(t, base+extra, Options{})
		b, _ := json.Marshal(m)
		if strings.Contains(string(b), "100.64.0.0/10") || strings.Contains(string(b), "IPNExtension") {
			t.Fatal("bypass escaped explicit enhanced-mode opt-in")
		}
	}
}
