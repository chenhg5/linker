package compile

import "testing"

func TestMACDeviceRuleCompilesToNativeMatcher(t *testing.T) {
	m := build(t, base+"rules: [\"SRC-MAC,02:00:00:00:00:01,DIRECT\", \"MATCH,Proxy\"]\n", Options{})
	for _, r := range rules(m) {
		if r["source_mac_address"] == "02:00:00:00:00:01" {
			if r["outbound"] != "DIRECT" {
				t.Fatal(r)
			}
			return
		}
	}
	t.Fatal("MAC matcher missing", rules(m))
}
