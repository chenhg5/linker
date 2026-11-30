package route

import (
	"testing"

	"github.com/chenhg5/linker/internal/profile"
)

const prof = `
proxies:
  - uri: "trojan://pw@hk.example.com:443#HK"
  - uri: "trojan://pw@us.example.com:443#US"
groups:
  - {name: Proxy, type: select, proxies: [AI, HK]}
  - {name: AI, type: select, proxies: [US, HK]}
rules:
  - DOMAIN-SUFFIX,openai.com,AI
  - PROCESS-NAME,Telegram,HK
  - IN-USER,work,US
  - DST-PORT,22,DIRECT
  - GEOSITE,cn,DIRECT
  - IP-CIDR,10.0.0.0/8,DIRECT
  - GEOIP,private,DIRECT,no-resolve
  - MATCH,Proxy
`

func resolved(t *testing.T, y string) *profile.Resolved {
	t.Helper()
	p, err := profile.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExplain(t *testing.T) {
	r := resolved(t, prof)
	sel := func(g string) string {
		if g == "AI" {
			return "HK"
		}
		return ""
	}
	cases := []struct {
		req       Request
		rule      string
		node      string
		uncertain int
	}{
		{Request{Host: "api.openai.com"}, "DOMAIN-SUFFIX,openai.com,AI", "HK", 0},
		{Request{Host: "notopenai.com"}, "MATCH,Proxy", "HK", 2}, // Proxy -> AI -> HK; GEOSITE and unresolved IP-CIDR are uncertain
		{Request{Host: "x.com", Process: "/Applications/Telegram.app/Contents/MacOS/Telegram"}, "PROCESS-NAME,Telegram,HK", "HK", 0},
		{Request{Host: "x.com", User: "work"}, "IN-USER,work,US", "US", 0},
		{Request{Host: "git.example.com", Port: 22}, "DST-PORT,22,DIRECT", "DIRECT", 0},
		{Request{Host: "10.1.2.3"}, "IP-CIDR,10.0.0.0/8,DIRECT", "DIRECT", 1},
		{Request{Host: "intranet.example.com", IPs: []string{"10.9.9.9"}}, "IP-CIDR,10.0.0.0/8,DIRECT", "DIRECT", 1},
		{Request{Host: "192.168.1.1"}, "GEOIP,private,DIRECT,no-resolve", "DIRECT", 1},
	}
	for _, tc := range cases {
		ex, err := Explain(r, tc.req, sel, false)
		if err != nil {
			t.Fatal(err)
		}
		if ex.Rule != tc.rule || ex.Node != tc.node || len(ex.Uncertain) != tc.uncertain {
			t.Errorf("%+v: got rule=%q node=%q uncertain=%d chain=%v", tc.req, ex.Rule, ex.Node, len(ex.Uncertain), ex.Chain)
		}
	}
}

func TestExplainUnresolvedDomainIsUncertain(t *testing.T) {
	r := resolved(t, prof)
	ex, _ := Explain(r, Request{Host: "unknown.example"}, nil, true)
	// GEOSITE and the IP-CIDR rule (domain not resolved) are uncertain.
	if len(ex.Uncertain) != 2 || ex.Node != "US" || len(ex.Steps) != 8 {
		t.Fatalf("got %+v", ex)
	}
}

func TestExplainModes(t *testing.T) {
	r := resolved(t, "mode: global\n"+prof)
	ex, _ := Explain(r, Request{Host: "a.com"}, nil, false)
	if ex.Policy != "Proxy" || ex.Rule != "" {
		t.Fatalf("global: %+v", ex)
	}
	r = resolved(t, "mode: direct\n"+prof)
	ex, _ = Explain(r, Request{Host: "a.com"}, nil, false)
	if ex.Node != "DIRECT" {
		t.Fatalf("direct: %+v", ex)
	}
	if _, err := Explain(r, Request{}, nil, false); err == nil {
		t.Fatal("expected error for empty host")
	}
}
