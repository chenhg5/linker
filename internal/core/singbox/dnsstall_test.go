package singbox

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/miekg/dns"
)

// slowDNS answers every A query with ip after delay; with delay < 0 it
// never answers.
func slowDNS(t *testing.T, delay time.Duration, ip string) string {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		if delay < 0 {
			return
		}
		time.Sleep(delay)
		m := new(dns.Msg)
		m.SetReply(q)
		if q.Question[0].Qtype == dns.TypeA {
			rr, _ := dns.NewRR(q.Question[0].Name + " 60 IN A " + ip)
			m.Answer = append(m.Answer, rr)
		}
		_ = w.WriteMsg(m)
	})}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return pc.LocalAddr().String()
}

// phoneDNS starts the iOS config with direct DNS at direct and a UDP port
// standing in for the TUN's DNS (the hijack answers any DNS packet), and
// returns that port's address.
func phoneDNS(t *testing.T, direct string) string {
	return phoneDNSWith(t, `"udp://`+direct+`"`, nil)
}

// phoneDNSWith is phoneDNS with direct as the profile's direct DNS server
// and edit applied to the DNS servers of the compiled config.
func phoneDNSWith(t *testing.T, direct string, edit func(servers []any)) string {
	y := fmt.Sprintf(`mode: rule
dns: {remote: [https://1.1.1.1/dns-query], direct: [%s]}
proxies:
  - {name: HK, type: shadowsocks, server: 127.0.0.1, port: 9, method: aes-128-gcm, password: x}
groups:
  - {name: Proxy, type: select, proxies: [HK]}
rules:
  - DOMAIN-SUFFIX,cn,DIRECT
  - IP-CIDR,10.0.0.0/8,DIRECT
  - GEOIP,cn,DIRECT
  - MATCH,Proxy
`, direct)
	cfg := compileProfile(t, y, compile.Options{Platform: compile.PlatformIOS})
	var m map[string]any
	if err := json.Unmarshal(cfg, &m); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(m["dns"].(map[string]any)["servers"].([]any))
	}
	port := freePort(t)
	m["inbounds"] = []any{map[string]any{"type": "direct", "tag": "tun-in", "listen": "127.0.0.1", "listen_port": port, "network": "udp"}}
	cfg, _ = json.Marshal(m)
	c := New()
	if err := c.Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Stop() })
	return fmt.Sprintf("127.0.0.1:%d", port)
}

func askA(t *testing.T, server, name string) (net.IP, time.Duration, error) {
	cl := &dns.Client{Timeout: 15 * time.Second}
	q := new(dns.Msg)
	q.SetQuestion(dns.Fqdn(name), dns.TypeA)
	start := time.Now()
	r, _, err := cl.Exchange(q, server)
	took := time.Since(start)
	if err != nil {
		return nil, took, err
	}
	for _, rr := range r.Answer {
		if a, ok := rr.(*dns.A); ok {
			return a.A, took, nil
		}
	}
	return nil, took, fmt.Errorf("no answer: %s", dns.RcodeToString[r.Rcode])
}

// A phone's lookup of a name waits for the direct resolver only so long
// (the IP rules' check): one that does not answer used to hold every new
// lookup for sing-box's 10-second DNS timeout. An answer in time still
// decides: an IP rule's address keeps its real answer, any other gets a
// fake IP.
func TestPhoneDNSDoesNotWaitOutDirect(t *testing.T) {
	fake := func(ip net.IP) bool { return ip != nil && ip[0] == 198 && ip[1]&0xfe == 18 }
	for _, tc := range []struct {
		name  string
		delay time.Duration
		ip    string
		real  bool // the direct answer, else a fake IP
	}{
		{"fast", 0, "93.184.216.34", false},
		{"fast-ip-rule", 0, "10.1.2.3", true},
		{"slow-ip-rule", 300 * time.Millisecond, "10.1.2.3", true},
		{"silent", -1, "93.184.216.34", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := phoneDNS(t, slowDNS(t, tc.delay, tc.ip))
			ip, took, err := askA(t, srv, "site."+tc.name+".example.org")
			if err != nil {
				t.Fatalf("%v after %v", err, took)
			}
			if tc.real && ip.String() != tc.ip || !tc.real && !fake(ip) {
				t.Fatalf("answer %v, want real %v: %v", ip, tc.real, tc.ip)
			}
			if took > 2500*time.Millisecond {
				t.Fatalf("took %v", took)
			}
			t.Logf("%v in %v", ip, took.Round(time.Millisecond))
		})
	}
}

// A phone's system resolver has public servers behind it (#290): when it
// stops answering, names the rules send direct (DOMAIN-SUFFIX,cn) get a
// real answer after the fallback's head start rather than none after
// sing-box's 10-second DNS timeout, and names that go through the IP rules'
// check keep their real answer rather than a fake IP after the check's
// 1 second. The system resolver and the public servers are stand-ins here.
func TestPhoneDNSFallsBack(t *testing.T) {
	silent := slowDNS(t, -1, "")
	public := slowDNS(t, 20*time.Millisecond, "10.1.2.3")
	srv := phoneDNSWith(t, "system", func(servers []any) {
		for _, x := range servers {
			s := x.(map[string]any)
			switch s["tag"] {
			case compile.TagDNSDirect + "-system":
				s["type"], s["server"], s["server_port"] = "udp", "127.0.0.1", port(silent)
			case compile.TagDNSDirect + "-fallback1", compile.TagDNSDirect + "-fallback2":
				s["server"], s["server_port"] = "127.0.0.1", port(public)
			}
		}
	})
	for _, name := range []string{"www.site.cn", "site.example.org", "www.site.cn", "another.cn"} {
		ip, took, err := askA(t, srv, name)
		if err != nil {
			t.Fatalf("%s: %v after %v", name, err, took)
		}
		if ip.String() != "10.1.2.3" || took > 900*time.Millisecond {
			t.Fatalf("%s: %v in %v, want the public servers' answer", name, ip, took)
		}
		t.Logf("%s: %v in %v", name, ip, took.Round(time.Millisecond))
	}
}

func port(addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return n
}
