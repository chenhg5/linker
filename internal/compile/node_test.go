package compile

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/node"
)

func TestNodeConfigNewProtocols(t *testing.T) {
	wg := node.Node{Name: "WG", Type: node.TypeWireGuard, Server: "1.2.3.4", Port: 2408, WireGuard: &node.WireGuard{
		PrivateKey: "priv", LocalAddress: []string{"172.16.0.2", "2606:4700::2"},
		Peers: []node.WireGuardPeer{{PublicKey: "pub", Reserved: []int{1, 2, 3}}, {Server: "wg2.example.com", Port: 51820, PublicKey: "pub2", AllowedIPs: []string{"10.0.0.0/8"}}},
	}}
	nc, err := NodeConfig(wg)
	if err != nil {
		t.Fatal(err)
	}
	e := nc.Endpoint
	peers := e["peers"].([]any)
	p1, p2 := peers[0].(obj), peers[1].(obj)
	if len(nc.Outbounds) != 0 || e["type"] != "wireguard" || e["tag"] != "WG" ||
		strings.Join(e["address"].([]string), ",") != "172.16.0.2/32,2606:4700::2/128" ||
		p1["address"] != "1.2.3.4" || p1["port"] != 2408 || strings.Join(p1["allowed_ips"].([]string), ",") != "0.0.0.0/0,::/0" ||
		p2["address"] != "wg2.example.com" || p2["allowed_ips"].([]string)[0] != "10.0.0.0/8" || p2["reserved"] != nil {
		t.Fatalf("wireguard endpoint: %v", e)
	}

	ss := node.Node{Name: "S", Type: node.TypeShadowsocks, Server: "s.example.com", Port: 443, Method: "2022-blake3-aes-128-gcm", Password: "k",
		ShadowTLS: &node.ShadowTLS{Version: 3, Password: "st", SNI: "www.apple.com", Fingerprint: "nope"}}
	nc, err = NodeConfig(ss)
	if err != nil {
		t.Fatal(err)
	}
	st := nc.Outbounds[1]
	if nc.Outbounds[0]["detour"] != "S/shadow-tls" || st["type"] != "shadowtls" || st["tag"] != "S/shadow-tls" || st["server"] != "s.example.com" ||
		st["tls"].(obj)["utls"].(obj)["fingerprint"] != "chrome" {
		t.Fatalf("shadowtls: %v", nc.Outbounds)
	}

	sn := node.Node{Name: "N", Type: node.TypeSnell, Server: "n.example.com", Port: 443, Password: "psk", Version: 5, Obfs: "http", ObfsHost: "h"}
	nc, _ = NodeConfig(sn)
	if o := nc.Outbounds[0]; o["version"] != 4 || o["obfs_mode"] != "http" || len(nc.Warnings) != 1 {
		t.Fatalf("snell v5: %v %v", o, nc.Warnings)
	}
	sn.Version, sn.Obfs = 6, ""
	nc, _ = NodeConfig(sn)
	if o := nc.Outbounds[0]; o["version"] != 6 || o["obfs_mode"] != nil {
		t.Fatalf("snell v6: %v", o)
	}

	hy := node.Node{Name: "H", Type: node.TypeHysteria2, Server: "h.example.com", Port: 443, Password: "pw", Ports: []string{"20000-30000", "443"}, HopInterval: "30s", TLS: &node.TLS{Enabled: true, Fingerprint: "weird"}}
	nc, _ = NodeConfig(hy)
	o := nc.Outbounds[0]
	if strings.Join(o["server_ports"].([]string), ",") != "20000:30000,443:443" || o["hop_interval"] != "30s" || len(nc.Warnings) != 1 || !strings.Contains(nc.Warnings[0], "weird") {
		t.Fatalf("hy2 hop: %v %v", o, nc.Warnings)
	}
	h1 := node.Node{Name: "H1", Type: node.TypeHysteria, Server: "h.example.com", Port: 443, Password: "a", UpMbps: 1, DownMbps: 2, TLS: &node.TLS{Enabled: true, ECH: &node.ECH{Enabled: true, Config: "QUJD"}}}
	nc, _ = NodeConfig(h1)
	tls := nc.Outbounds[0]["tls"].(obj)
	if tls["alpn"].([]string)[0] != "hysteria" || strings.Join(tls["ech"].(obj)["config"].([]string), "|") != "-----BEGIN ECH CONFIGS-----|QUJD|-----END ECH CONFIGS-----" {
		t.Fatalf("hysteria tls: %v", tls)
	}
}
