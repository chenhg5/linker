package node

import (
	"strings"
	"testing"
)

func TestSurgePolicySubscription(t *testing.T) {
	for _, prefix := range []string{"", "[Proxy]\n"} {
		r, err := ParseSubscription([]byte(prefix + "Example = ss, example.test, 8388, encrypt-method=aes-128-gcm, password=\"fake,only=secret\"\n"))
		if err != nil || len(r.Nodes) != 1 || r.Format != "surge" {
			t.Fatalf("subscription parsing failed %v", err)
		}
		if !strings.Contains(r.Nodes[0].Password, ",") {
			t.Fatal("quoted comma lost")
		}
	}
}
func TestSurgeErrorsHideValues(t *testing.T) {
	_, _, _, err := FromSurge("Example", "trojan, host.test, 443, password=fake-secret, unsupported=fake-sensitive")
	if err == nil || strings.Contains(err.Error(), "fake-") {
		t.Fatal("invalid or unsafe diagnostic")
	}
}

func TestSurgeSnellUsesSharedNodeFields(t *testing.T) {
	n, _, notes, err := FromSurge("Example", "snell, example.invalid, 443, psk=fake-only, obfs=tls, obfs-host=example.invalid, reuse=true")
	if err != nil || n.Type != TypeSnell || n.Version != 4 || n.Password == "" || n.Obfs != "tls" || n.ObfsHost != "example.invalid" || len(notes) != 1 {
		t.Fatal("Snell parameters were lost")
	}
	if _, _, _, err := FromSurge("Example", "snell, example.invalid, 443, psk=fake-only, version=6, obfs=tls"); err == nil {
		t.Fatal("Snell v6 accepted incompatible obfs")
	}
}

func TestSurgeUnsupportedSubscriptionDoesNotReplaceCache(t *testing.T) {
	if _, err := ParseSubscription([]byte("[Proxy]\nExample = snell, example.invalid, 443, psk=fake-only, version=1\n")); err == nil {
		t.Fatal("all-unsupported subscription must fail rather than replace nodes with an empty list")
	}
	for _, input := range []string{"socks5-tls, example.invalid, 443", "ss, example.invalid, 443, encrypt-method=aes-128-gcm, password=fake-only, tls=true", "http, example.invalid, 80, ws=true"} {
		if _, _, _, err := FromSurge("Example", input); err == nil {
			t.Fatal("unsupported secure transport was silently changed")
		}
	}
}
