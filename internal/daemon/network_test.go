package daemon

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/netinfo"
	"github.com/chenhg5/linker/internal/profile"
)

// liveCore runs nothing but remembers what it was told, like a real core:
// its select groups follow Start's config and Select.
type liveCore struct {
	nopCore
	on      bool
	starts  int
	cfgs    []string
	sel     map[string]string
	selects []string
}

func (c *liveCore) Check([]byte) error { return nil }
func (c *liveCore) Start(cfg []byte) error {
	c.on, c.starts = true, c.starts+1
	c.cfgs = append(c.cfgs, string(cfg))
	return nil
}
func (c *liveCore) Stop() error   { c.on = false; return nil }
func (c *liveCore) Running() bool { return c.on }
func (c *liveCore) Select(g, m string) error {
	if c.sel == nil {
		c.sel = map[string]string{}
	}
	c.sel[g] = m
	c.selects = append(c.selects, g+"="+m)
	return nil
}
func (c *liveCore) Groups() ([]core.GroupState, error) {
	return []core.GroupState{{Name: "Proxy", Type: "select", Members: []string{"hk", "jp"}, Selected: c.sel["Proxy"]}}, nil
}
func (c *liveCore) Totals() (int64, int64, error)           { return 0, 0, nil }
func (c *liveCore) Connections() ([]core.Connection, error) { return nil, nil }
func (c *liveCore) CloseConnection(string) error            { return nil }

const policyProfile = `mode: rule
listen: 127.0.0.1:27991
proxies:
  - {name: hk, type: socks, server: 10.0.0.1, port: 1080}
  - {name: jp, type: socks, server: 10.0.0.2, port: 1080}
groups:
  - {name: Proxy, type: select, proxies: [hk, jp]}
rules:
  - MATCH,Proxy
network_policies:
  - name: Home
    match: {router: ["a4:2b:b0:01:02:03"]}
    mode: direct
  - name: Office
    match: {cidr: [10.20.0.0/16]}
    select: {Proxy: jp}
`

var (
	homeNet   = netinfo.Snapshot{Interface: "en0", Type: netinfo.TypeWiFi, Gateway: netip.MustParseAddr("192.168.1.1"), RouterMAC: "a4:2b:b0:01:02:03", SSIDHidden: true}
	officeNet = netinfo.Snapshot{Interface: "en4", Type: netinfo.TypeEthernet, Addrs: []netip.Prefix{netip.MustParsePrefix("10.20.3.4/16")}, Gateway: netip.MustParseAddr("10.20.0.1"), RouterMAC: "00:aa:bb:cc:dd:ee"}
	cafeNet   = netinfo.Snapshot{Interface: "en0", Type: netinfo.TypeWiFi, Gateway: netip.MustParseAddr("172.16.0.1"), RouterMAC: "00:11:22:33:44:55", SSIDHidden: true}
)

func newPolicyService(t *testing.T) (*Service, *liveCore, string) {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(policyProfile), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &liveCore{}
	s, err := New(Config{Home: home, Core: c, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	s.setNetwork(cafeNet)
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	// The person picked hk by hand.
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "hk"}); err != nil {
		t.Fatal(err)
	}
	return s, c, home
}

func TestNetworkPolicySwitching(t *testing.T) {
	s, c, home := newPolicyService(t)
	starts := c.starts

	// The office sets a line: switched live, no reload.
	s.setNetwork(officeNet)
	if c.starts != starts || c.sel["Proxy"] != "jp" {
		t.Fatalf("office: starts %d->%d, Proxy=%q", starts, c.starts, c.sel["Proxy"])
	}
	if st := s.Status(); st.NetworkPolicy != "Office" || st.Mode != "rule" {
		t.Fatalf("office status = %+v", st)
	}
	// The same network again changes nothing.
	s.setNetwork(officeNet)
	if c.starts != starts || len(c.selects) != 2 {
		t.Fatalf("same network: starts %d, selects %v", c.starts, c.selects)
	}

	// Home sets a mode: one reload, in direct mode; Proxy goes back to hk.
	s.setNetwork(homeNet)
	if c.starts != starts+1 || !strings.Contains(c.cfgs[len(c.cfgs)-1], `"final": "DIRECT"`) && !strings.Contains(c.cfgs[len(c.cfgs)-1], `"DIRECT"`) {
		t.Fatalf("home: starts %d, cfg %.200s", c.starts, c.cfgs[len(c.cfgs)-1])
	}
	if st := s.Status(); st.Mode != "direct" || st.NetworkPolicy != "Home" {
		t.Fatalf("home status = %+v", st)
	}
	if c.sel["Proxy"] != "hk" {
		t.Fatalf("home: Proxy=%q, want the person's hk", c.sel["Proxy"])
	}

	// Nothing of it was saved: the profile is still rule, the saved pick hk.
	b, _ := os.ReadFile(filepath.Join(home, "profile.yaml"))
	st, _ := os.ReadFile(filepath.Join(home, "state.json"))
	if !strings.Contains(string(b), "mode: rule") || strings.Contains(string(st), `"jp"`) {
		t.Fatalf("saved:\n%s\n%s", b, st)
	}

	// Another network: back to rule mode (one reload) and hk.
	s.setNetwork(cafeNet)
	if st := s.Status(); c.starts != starts+2 || st.Mode != "rule" || st.NetworkPolicy != "" || c.sel["Proxy"] != "hk" {
		t.Fatalf("cafe: starts %d, status %+v, Proxy=%q", c.starts, st, c.sel["Proxy"])
	}
	if ev := s.Events(20); !strings.Contains(eventText(ev), `on the network of "Office": Proxy → jp`) || !strings.Contains(eventText(ev), `left the network of "Home"`) {
		t.Fatalf("events: %s", eventText(ev))
	}
}

func eventText(ev api.EventList) string {
	var b strings.Builder
	for _, e := range ev.Events {
		b.WriteString(e.Text + "\n")
	}
	return b.String()
}

func TestNetworkPolicyHandChoiceWins(t *testing.T) {
	s, c, _ := newPolicyService(t)
	s.setNetwork(officeNet)
	// Picked by hand on this network: it stays, and is the person's.
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "hk"}); err != nil {
		t.Fatal(err)
	}
	if n := s.NetworkInfo(); n.Policy != "Office" || len(n.Select) != 0 {
		t.Fatalf("after hand pick: %+v", n)
	}
	// A reload (another setting) keeps hk.
	if _, err := s.SetMode(api.ModeRequest{Mode: "global"}); err != nil {
		t.Fatal(err)
	}
	if c.sel["Proxy"] != "hk" {
		t.Fatalf("after reload Proxy=%q", c.sel["Proxy"])
	}

	// At home, the mode chosen by hand wins over the policy's direct.
	s.setNetwork(homeNet)
	if s.Status().Mode != "direct" {
		t.Fatal("home did not set direct")
	}
	if _, err := s.SetMode(api.ModeRequest{Mode: "rule"}); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Mode != "rule" || st.NetworkPolicy != "Home" {
		t.Fatalf("hand mode at home: %+v", st)
	}
}

func TestSetNetworkPolicyHere(t *testing.T) {
	s, _, _ := newPolicyService(t)
	s.setNetwork(cafeNet)
	ch, err := s.SetNetworkPolicy(api.NetworkPolicyRequest{Policy: profileNetworkPolicy("Cafe", "direct"), Here: true})
	if err != nil || !ch.Applied {
		t.Fatalf("%+v %v", ch, err)
	}
	n := s.NetworkInfo()
	if n.Policy != "Cafe" || len(n.Policies) != 3 || n.Policies[2].Match.Router[0] != cafeNet.RouterMAC || s.Status().Mode != "direct" {
		t.Fatalf("after add: %+v", n)
	}
	if _, err := s.SetNetworkPolicy(api.NetworkPolicyRequest{Remove: "Cafe"}); err != nil {
		t.Fatal(err)
	}
	if n := s.NetworkInfo(); n.Policy != "" || len(n.Policies) != 2 || s.Status().Mode != "rule" {
		t.Fatalf("after remove: %+v", n)
	}
	if _, err := s.SetNetworkPolicy(api.NetworkPolicyRequest{Remove: "Nope"}); err == nil {
		t.Fatal("removing a missing policy")
	}
	// A policy that does not validate changes nothing.
	bad := profileNetworkPolicy("Bad", "")
	if _, err := s.SetNetworkPolicy(api.NetworkPolicyRequest{Policy: bad, Here: true}); err == nil {
		t.Fatal("policy without mode or select accepted")
	}
	if n := s.NetworkInfo(); len(n.Policies) != 2 {
		t.Fatalf("bad policy saved: %+v", n.Policies)
	}
}

func TestRemovingPolicyRestoresPick(t *testing.T) {
	s, c, home := newPolicyService(t)
	s.setNetwork(officeNet)
	if _, err := s.SetNetworkPolicy(api.NetworkPolicyRequest{Remove: "Office"}); err != nil {
		t.Fatal(err)
	}
	st, _ := os.ReadFile(filepath.Join(home, "state.json"))
	if c.sel["Proxy"] != "hk" || strings.Contains(string(st), `"jp"`) {
		t.Fatalf("Proxy=%q state=%s", c.sel["Proxy"], st)
	}
}

func TestWatchNetworkReads(t *testing.T) {
	s, _, _ := newPolicyService(t)
	s.netRead = func(context.Context) (netinfo.Snapshot, error) { return officeNet, nil }
	s.refreshNetwork(context.Background())
	if n, known := s.Network(); !known || n.Interface != "en4" || s.NetworkInfo().Policy != "Office" {
		t.Fatalf("network = %+v %v", n, known)
	}
}

func profileNetworkPolicy(name, mode string) profile.NetworkPolicy {
	return profile.NetworkPolicy{Name: name, Mode: mode}
}
