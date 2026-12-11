package compile

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/profile"
)

func TestLANGateway(t *testing.T) {
	p, err := profile.Parse([]byte(base + "tun: true\nrules:\n  - MATCH,Proxy\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	gw := &LANGateway{DNS: []netip.Addr{netip.MustParseAddr("192.168.1.20")}, TUNName: "Linker"}
	res, err := SingBox(r, Options{LANGateway: gw})
	if err != nil {
		t.Fatal(err)
	}
	cfg := res.JSON()
	if !HasLANGateway(cfg) {
		t.Fatal("no LAN DNS")
	}
	ins := compact(res.Config["inbounds"])
	for _, want := range []string{`{"listen":"192.168.1.20","listen_port":53,"tag":"lan-dns-0","type":"direct"}`, `"interface_name":"Linker"`} {
		if !strings.Contains(ins, want) {
			t.Errorf("inbounds lack %s: %s", want, ins)
		}
	}
	rs := rules(res.Config)
	// Right after sniffing and the computer's own DNS: the private-source
	// gate, then the devices' DNS.
	var first, second map[string]any
	for i, rule := range rs {
		if rule["action"] == "reject" && rule["invert"] == true {
			first, second = rule, rs[i+1]
			break
		}
	}
	if first == nil || !strings.Contains(compact(first["inbound"]), "tun-in") || !strings.Contains(compact(first["source_ip_cidr"]), "192.168.0.0/16") {
		t.Fatalf("private-source rule: %v", rs)
	}
	if compact(second) != `{"action":"hijack-dns","inbound":["lan-dns-0"]}` {
		t.Fatalf("LAN DNS rule: %v", second)
	}

	// Port 53 taken: the listeners go, the gateway stays.
	stripped, err := WithoutLANDNS(cfg)
	if err != nil || HasLANGateway(stripped) {
		t.Fatalf("strip: %v", err)
	}
	var back map[string]any
	json.Unmarshal(stripped, &back)
	s := compact(back["route"])
	if strings.Contains(s, "lan-dns") || !strings.Contains(s, `"inbound":["tun-in"]`) {
		t.Fatalf("stripped route: %s", s)
	}

	// No gateway without enhanced mode, or on a phone.
	p.TUN = false
	r, _ = p.Resolve(nil)
	res, _ = SingBox(r, Options{LANGateway: gw})
	if HasLANGateway(res.JSON()) || strings.Contains(compact(res.Config["route"]), "source_ip_cidr") {
		t.Fatal("gateway without TUN")
	}
	p.TUN = true
	r, _ = p.Resolve(nil)
	res, _ = SingBox(r, Options{LANGateway: gw, Platform: PlatformIOS})
	if HasLANGateway(res.JSON()) {
		t.Fatal("gateway on a phone")
	}
}
