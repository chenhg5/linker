package daemon

import (
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/helperrev"
)

func TestMACDeviceDoesNotBorrowAnotherDHCPLeasesName(t *testing.T) {
	previous := dhcpLeases
	t.Cleanup(func() { dhcpLeases = previous })
	dhcpLeases = filepath.Join(t.TempDir(), "leases")
	if err := os.WriteFile(dhcpLeases, []byte("0 02:00:00:00:00:01 198.51.100.20 former-device *\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, h := newHistService(t)
	s.usage.noLocals = true
	ip := netip.MustParseAddr("198.51.100.20")
	mac := "02:00:00:00:00:02"
	s.readNeighbors = func() (map[netip.Addr]string, error) { return map[netip.Addr]string{ip: mac}, nil }
	h.open = []core.Connection{{ID: "new", SourceIP: ip.String(), SourceMAC: mac, Inbound: "mixed"}}
	list, err := s.Devices()
	if err != nil || len(list.Devices) != 1 || list.Devices[0].Name != "" {
		t.Fatal("borrowed former DHCP occupant's name", list, err)
	}
	if err := os.WriteFile(dhcpLeases, []byte("0 "+mac+" 198.51.100.20 current-device *\n"), 0600); err != nil {
		t.Fatal(err)
	}
	list, err = s.Devices()
	if err != nil || list.Devices[0].Name != "current-device" {
		t.Fatal("lost a DHCP name belonging to the same MAC", list, err)
	}
}

type capableDeviceHelper struct{ versionedHelperCore }

func (capableDeviceHelper) HelperDeviceMACIdentity() bool { return true }

func TestOldHelperMACStartsAndRefreshesWithoutRevisionGate(t *testing.T) {
	s, revision, starts := newStaleService(t, true, "old")
	ip := netip.MustParseAddr("198.51.100.20")
	mac := "02:00:00:00:00:01"
	table := map[netip.Addr]string{ip: mac}
	s.readNeighbors = func() (map[netip.Addr]string, error) { return table, nil }
	if _, err := s.RouteDevice(api.DeviceRoute{MAC: mac, Via: "direct"}); err != nil || *starts == 0 || !s.core.Running() {
		t.Fatal("old Helper MAC profile did not start", err)
	}
	cfg, err := s.Compiled()
	if err != nil || !strings.Contains(string(cfg), ip.String()+"/32") || strings.Contains(string(cfg), "source_mac_address") {
		t.Fatal(string(cfg), err)
	}
	before := *starts
	delete(table, ip)
	newIP := netip.MustParseAddr("198.51.100.21")
	table[newIP] = mac
	s.refreshDeviceBindings()
	if *starts != before+1 || !slices.Equal(s.runDeviceFallback[mac], []string{newIP.String() + "/32"}) {
		t.Fatal("address change was not refreshed", s.runDeviceFallback)
	}
	table[netip.MustParseAddr("198.51.100.99")] = "02:00:00:00:00:99"
	unchanged := *starts
	s.refreshDeviceBindings()
	if *starts != unchanged {
		t.Fatal("unrelated neighbor churn reloaded core")
	}
	delete(table, newIP)
	s.refreshDeviceBindings()
	if len(s.runDeviceFallback[mac]) != 0 {
		t.Fatal("unknown MAC retained old IP")
	}
	p := s.prof.Clone()
	p.SubRules = map[string][]string{"devices": {"NOT,((SRC-MAC," + mac + ")),DIRECT"}}
	if _, _, _, err := s.build(p); err != nil {
		t.Fatal("nested unknown MAC prevents starting", err)
	}
	// Same revision is not a capability, and another revision is not a denial.
	*revision = helperrev.Revision
	if _, _, _, err := s.build(s.prof); err != nil || s.builtDeviceFallback == nil {
		t.Fatal("revision substituted for capability", err)
	}
	*revision = "old"
	s.stopBackground() // the fixture swaps an otherwise immutable Core after joining its locator
	s.core = capableDeviceHelper{s.core.(versionedHelperCore)}
	_, _, cfg, err = s.build(s.prof)
	if err != nil || s.builtDeviceFallback != nil || !strings.Contains(string(cfg), "source_mac_address") {
		t.Fatal("capable different-revision Helper downgraded", err)
	}
}

func TestMACRowShowsEffectiveAddressRuleAndGoneMarker(t *testing.T) {
	s, _ := newHistService(t)
	ip := netip.MustParseAddr("198.51.100.20")
	mac := "02:00:00:00:00:01"
	s.readNeighbors = func() (map[netip.Addr]string, error) { return map[netip.Addr]string{ip: mac}, nil }
	s.prof.DeviceNames = map[string]string{"mac:" + mac: "TV"}
	s.prof.Rules = append([]string{"SRC-IP-CIDR," + ip.String() + "/32,REJECT"}, s.prof.Rules...)
	check := func() {
		t.Helper()
		list, err := s.Devices()
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list.Devices {
			if d.MAC == mac {
				if d.Route != "reject" || d.AddressRule != ip.String() || len(d.AddressRules) != 1 || d.BindMAC != mac {
					t.Fatal("MAC row falsely says follow", d)
				}
				return
			}
		}
		t.Fatal("missing MAC row")
	}
	check()
	if _, err := s.RouteDevice(api.DeviceRoute{MAC: mac, Via: "follow"}); err != nil {
		t.Fatal(err)
	}
	check()
	s.prof.Rules = append([]string{"SRC-MAC," + mac + ",missing-line"}, s.prof.Rules...)
	list, err := s.Devices()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range list.Devices {
		if d.MAC == mac && (d.Gone == nil || d.Route != "node:missing-line") {
			t.Fatal("MAC rule lost gone marker", d)
		}
	}
}

func TestMACRouteFollowsCurrentIdentityAndBindIsExplicit(t *testing.T) {
	s, _ := newHistService(t)
	ip := netip.MustParseAddr("198.51.100.20")
	mac := "02:00:00:00:00:01"
	table := map[netip.Addr]string{ip: mac}
	s.readNeighbors = func() (map[netip.Addr]string, error) { return table, nil }
	old := "SRC-IP-CIDR,198.51.100.20/32,REJECT"
	s.prof.Rules = append([]string{old}, s.prof.Rules...)
	before := slices.Clone(s.prof.Rules)
	if _, err := s.RouteDevice(api.DeviceRoute{IP: ip.String(), Via: "direct", DryRun: true}); err != nil || !slices.Equal(before, s.prof.Rules) {
		t.Fatal("dry-run changed rules", err)
	}
	if _, err := s.RouteDevice(api.DeviceRoute{IP: ip.String(), Via: "direct"}); err != nil {
		t.Fatal(err)
	}
	if s.prof.Rules[0] != "SRC-MAC,"+mac+",DIRECT" || !slices.Contains(s.prof.Rules, old) {
		t.Fatal("silently converted old IP rule", s.prof.Rules)
	}
	if _, err := s.RouteDevice(api.DeviceRoute{IP: ip.String(), MAC: mac, Bind: true}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(s.prof.Rules, old) || s.prof.Rules[0] != "SRC-MAC,"+mac+",REJECT" {
		t.Fatal(s.prof.Rules)
	}
	table[ip] = "02:00:00:00:00:02"
	if _, err := s.RouteDevice(api.DeviceRoute{IP: ip.String(), MAC: mac, Bind: true}); err == nil {
		t.Fatal("stale identity converted a reused address")
	}
	delete(table, ip)
	if _, err := s.RouteDevice(api.DeviceRoute{MAC: mac, Via: "follow"}); err != nil {
		t.Fatal(err)
	}
	for _, line := range s.prof.Rules {
		if line == "SRC-MAC,"+mac+",REJECT" {
			t.Fatal("offline MAC rule could not be removed")
		}
	}
}

func TestDeviceNameDryRunPersistsWithMACAndDoesNotRestartCore(t *testing.T) {
	s, h := newHistService(t)
	ip := netip.MustParseAddr("198.51.100.20")
	mac := "02:00:00:00:00:01"
	s.readNeighbors = func() (map[netip.Addr]string, error) { return map[netip.Addr]string{ip: mac}, nil }
	starts := 0
	s.core = countingCore{fakeCore: h.fakeCore, n: &starts}
	rev := s.rev
	if _, err := s.NameDevice(api.DeviceName{IP: ip.String(), Name: "Living room", DryRun: true}); err != nil || s.rev != rev || len(s.prof.DeviceNames) != 0 {
		t.Fatal(err)
	}
	if _, err := s.NameDevice(api.DeviceName{IP: ip.String(), Name: "Living room"}); err != nil {
		t.Fatal(err)
	}
	if s.prof.DeviceNames["mac:"+mac] != "Living room" || !h.Running() || starts != 0 {
		t.Fatal("name did not follow MAC")
	}
	list, err := s.Devices()
	if err != nil || len(list.Devices) != 1 || list.Devices[0].Name != "Living room" || !list.Devices[0].CustomName {
		t.Fatal(list, err)
	}
	for _, bad := range []string{"bad\nname", string([]byte{0xff})} {
		if _, err := s.NameDevice(api.DeviceName{MAC: mac, Name: bad}); err == nil {
			t.Fatal("accepted invalid name")
		}
	}
}

func TestMACUsageSurvivesAddressChangesAndLegacyUsageIsNotClaimed(t *testing.T) {
	s, h := newHistService(t)
	s.usage.noLocals = true
	mac := "02:00:00:00:00:01"
	ip := netip.MustParseAddr("198.51.100.20")
	table := map[netip.Addr]string{ip: mac}
	s.readNeighbors = func() (map[netip.Addr]string, error) { return table, nil }
	now := time.Now()
	h.open = []core.Connection{{ID: "old", SourceIP: ip.String(), Inbound: "mixed", Download: 25}}
	s.sampleUsage(now)
	h.open = []core.Connection{{ID: "one", SourceIP: ip.String(), SourceMAC: mac, Inbound: "mixed", Download: 100}}
	s.sampleUsage(now)
	delete(table, ip)
	table[netip.MustParseAddr("198.51.100.21")] = mac
	table[netip.MustParseAddr("2001:db8::21")] = mac
	h.open = []core.Connection{{ID: "two", SourceIP: "198.51.100.21", SourceMAC: mac, Inbound: "mixed", Download: 200}, {ID: "v6", SourceIP: "2001:db8::21", SourceMAC: mac, Inbound: "mixed", Download: 300}}
	s.sampleUsage(now)
	list, err := s.Devices()
	if err != nil {
		t.Fatal(err)
	}
	var current, legacy api.Device
	for _, d := range list.Devices {
		if d.MAC == mac {
			current = d
		}
		if d.ID == "ip:"+ip.String() {
			legacy = d
		}
	}
	if current.Down != 600 || len(current.Addresses) != 2 || legacy.Down != 25 || legacy.MAC != "" {
		t.Fatalf("current=%+v legacy=%+v", current, legacy)
	}
	series, err := s.UsageSeries(url.Values{"by": {"device"}, "range": {"today"}})
	if err != nil || series.Down != 625 {
		t.Fatal(series, err)
	}
}
