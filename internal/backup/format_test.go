package backup

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/netinfo"
	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

func testProfile() *profile.Profile {
	p := profile.Default()
	p.Proxies = []profile.ProxyEntry{{Node: node.Node{Name: "test-node", Type: node.TypeSOCKS, Server: "127.0.0.1", Port: 12345, Username: "fixture-user", Password: "fixture-password", PluginOp: "fixture-plugin", UUID: "fixture-uuid", ObfsPassword: "fixture-obfs", Transport: &node.Transport{Type: "ws", Path: "fixture-path", ServiceName: "fixture-service", Headers: map[string]string{"Authorization": "fixture-header"}}, TLS: &node.TLS{Enabled: true, Reality: &node.Reality{PublicKey: "fixture-key", ShortID: "fixture-short-id"}}}}}
	p.Subscriptions = []profile.Subscription{{Name: "test-sub", URL: "https://fixture.invalid/sub-private"}}
	p.RuleSets = []profile.RuleSet{{Name: "test-list", URL: "https://fixture.invalid/list-private", Format: "source"}}
	p.Groups = []profile.Group{{Name: "Proxy", Type: "select", Proxies: []string{"test-node", "DIRECT"}, URL: "https://fixture.invalid/group-private"}}
	p.Rules = []string{"DOMAIN-SUFFIX,example.com,DIRECT", "MATCH,Proxy"}
	p.NetworkPolicies = []profile.NetworkPolicy{{Name: "Home", Mode: "direct", Match: netinfo.Matcher{CIDR: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}}}
	p.DNS.Remote = []string{"https://fixture.invalid/dns-private"}
	p.TestURL = "https://fixture.invalid/test-private"
	return p
}
func TestPublicExportDoesNotMutateOrLeak(t *testing.T) {
	p := testProfile()
	before, _ := json.Marshal(p)
	d, err := Export(p, map[string]string{"Proxy": "test-node"}, false)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := Encode(d)
	for _, secret := range []string{"fixture-user", "fixture-password", "fixture-plugin", "fixture-uuid", "fixture-obfs", "fixture-path", "fixture-service", "fixture-header", "fixture-key", "fixture-short-id", "sub-private", "list-private", "group-private", "dns-private", "test-private"} {
		if bytes.Contains(encoded, []byte(secret)) {
			t.Fatal("public export leaked a sensitive fixture field")
		}
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(before, after) {
		t.Fatal("redaction modified live profile")
	}
	if len(d.Profile.NetworkPolicies) != 1 || d.Selected["Proxy"] != "test-node" {
		t.Fatal("portable config was lost")
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	restored, issues, err := Prepare(decoded, p)
	if err != nil || len(issues) > 0 {
		t.Fatalf("public restore rejected matching identity: %v %v", err, issues)
	}
	if !reflect.DeepEqual(restored, p) {
		t.Fatal("matching public restore lost configuration")
	}
}
func TestFullRoundTripAndShareURI(t *testing.T) {
	p := testProfile()
	uri := "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:fixture-share-password")) + "@127.0.0.1:23456#shared-node"
	p.Proxies = append(p.Proxies, profile.ProxyEntry{URI: uri})
	pub, err := Export(p, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Encode(pub)
	if bytes.Contains(b, []byte(uri)) || bytes.Contains(b, []byte("fixture-share-password")) {
		t.Fatal("share URI leaked")
	}
	full, err := Export(p, map[string]string{"Proxy": "test-node"}, true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = Encode(full)
	decoded, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	restored, issues, err := Prepare(decoded, profile.Default())
	if err != nil || len(issues) > 0 {
		t.Fatal("full restore should not require current secrets")
	}
	if restored.Proxies[1].Password != "fixture-share-password" || restored.Subscriptions[0].URL != p.Subscriptions[0].URL {
		t.Fatal("full backup lost credentials")
	}
	if bytes.Contains(b, []byte("helper_core")) || bytes.Contains(b, []byte("cache.db")) {
		t.Fatal("runtime state entered backup")
	}
}
func TestPublicRestorePreservesNewSecretsAndBlocksMissing(t *testing.T) {
	p := testProfile()
	d, _ := Export(p, nil, false)
	p.Proxies[0].Password = "new-fixture-password"
	got, issues, err := Prepare(d, p)
	if err != nil || len(issues) > 0 || got.Proxies[0].Password != "new-fixture-password" {
		t.Fatal("existing secrets were overwritten")
	}
	_, issues, err = Prepare(d, profile.Default())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(issues, "node: test-node") || !slices.Contains(issues, "subscription: test-sub") {
		t.Fatal("missing identities were not listed")
	}
	p.Proxies[0].Server = "192.0.2.2"
	_, issues, err = Prepare(d, p)
	if err != nil || !slices.Contains(issues, "node: test-node") {
		t.Fatal("credentials were copied to a changed server identity")
	}
	p = testProfile()
	p.Proxies[0].Password = ""
	_, issues, err = Prepare(d, p)
	if err != nil || !slices.Contains(issues, "node: test-node") {
		t.Fatal("missing credential field accepted")
	}
}
func TestBackupValidationAndRedactedDiff(t *testing.T) {
	p := testProfile()
	d, _ := Export(p, nil, false)
	d.Profile.Proxies[0].Password = "smuggled-fixture"
	if _, _, err := Prepare(d, p); err == nil {
		t.Fatal("public payload accepted credentials")
	}
	for _, b := range [][]byte{[]byte(`{`), []byte(`{"format":"other","version":1}`), []byte(strings.Repeat("x", MaxSize+1))} {
		if _, err := Decode(b); err == nil {
			t.Fatal("invalid document accepted")
		}
	}
	old := testProfile()
	next := old.Clone()
	next.Proxies[0].Password = "changed-private"
	next.Rules = []string{"MATCH,Proxy", "DOMAIN-SUFFIX,example.com,DIRECT"}
	changes := Diff(old, next, nil, nil)
	b, _ := json.Marshal(changes)
	if bytes.Contains(b, []byte("changed-private")) || bytes.Contains(b, []byte("fixture-password")) || bytes.Contains(b, []byte("sub-private")) {
		t.Fatal("difference leaked credentials")
	}
	if !slices.ContainsFunc(changes, func(d Difference) bool {
		return d.Section == "nodes" && d.Kind == "modified" && slices.Contains(d.Fields, "password")
	}) || !slices.ContainsFunc(changes, func(d Difference) bool { return d.Section == "rules" && d.Kind == "reordered" }) {
		t.Fatal("sensitive or ordering change was missed")
	}
	full, _ := Export(old, nil, true)
	b, _ = Encode(full)
	b = bytes.Replace(b, []byte(`"version": 1`), []byte(`"version": 99`), 1)
	if _, err := Decode(b); err == nil {
		t.Fatal("unknown version accepted")
	}
}
