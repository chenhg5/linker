package sysproxy

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestValidBypass(t *testing.T) {
	for _, e := range []string{"example.com", "*.corp.example", "nas", "My-Host_1.lan", "10.1.2.3", "fe80::1", "10.*", "10.20.*", "10.20.30.*", "10.20.0.0/16", "fd00::/8", "xn--fiqs8s"} {
		if !ValidBypass(e) {
			t.Errorf("%q refused", e)
		}
	}
	for _, e := range []string{"", "*", "*.*", "*.", ".example.com", "a..b", "-setwebproxy", "a.-b", "0.0.0.0/0", "::/0", "a;b", "a,b", "a b", "'a'", "<local>", "10.20", "300.1.1.1", "256.*", "010.*", "1.2.3.4.*", "fe80::1%en0", "http://a", "a:80", "exämple.com", "10.0.0.0/33", strings.Repeat("a", 64)} {
		if ValidBypass(e) {
			t.Errorf("%q taken", e)
		}
	}
}

func TestWithBypass(t *testing.T) {
	got := withBypass([]string{"*.corp.example", "localhost", "a;b", "10.20.0.0/16", "*.corp.example"})
	if want := append(slices.Clone(Bypass), "*.corp.example", "10.20.0.0/16"); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := withBypass(nil); !slices.Equal(got, Bypass) {
		t.Errorf("nothing extra: %v", got)
	}
}

// Windows knows no ranges: they become the wildcards that cover them.
func TestWindowsOverrideRanges(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"10.20.0.0/16", "10.20.*"},
		{"10.0.0.0/8", "10.*"},
		{"172.16.0.0/14", "172.16.*;172.17.*;172.18.*;172.19.*"},
		{"192.168.9.77/24", "192.168.9.*"},
		{"203.0.113.4/31", "203.0.113.4;203.0.113.5"},
		{"203.0.113.7/32", "203.0.113.7"},
		{"fd00::/8", ""},
		{"*.corp.example", "*.corp.example"},
	} {
		if got := windowsOverride([]string{c.in}); got != c.want {
			t.Errorf("%s: %q, want %q", c.in, got, c.want)
		}
	}
	if n := len(wildcards(netip.MustParsePrefix("0.0.0.0/1"))); n != 128 {
		t.Errorf("a /1 gives %d entries", n)
	}
}

func TestNetworkSetupBypass(t *testing.T) {
	f := &fakeMac{on: map[string]string{}}
	if err := (networkSetup{run: f.run}).enable("127.0.0.1", 7890, withBypass([]string{"*.corp.example", "10.20.0.0/16"})); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.writes, "-setproxybypassdomains Wi-Fi localhost 127.0.0.1 ::1 *.local 10.* 172.16.* 192.168.* *.corp.example 10.20.0.0/16") {
		t.Fatalf("writes %v", f.writes)
	}
}
