package integration

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
)

// `profile get` hides node secrets unless --secrets, and `profile set`
// with the hidden form keeps them.
func TestProfileGetHidesSecrets(t *testing.T) {
	h := newHarness(t)
	const pw = "CliFixturePw-55"
	h.ok(nil, "node", "import", "--text", "trojan://"+pw+"@127.0.0.1:9#cli-tr")
	var masked, full api.Profile
	h.ok(&masked, "profile", "get")
	if !masked.SecretsHidden || strings.Contains(masked.YAML, pw) || !strings.Contains(masked.YAML, "***") {
		t.Fatalf("profile get: hidden %v\n%s", masked.SecretsHidden, masked.YAML)
	}
	h.ok(&full, "profile", "get", "--secrets")
	if full.SecretsHidden || !strings.Contains(full.YAML, pw) {
		t.Fatalf("profile get --secrets lacks the password")
	}
	if code, out, errs := h.runIn(masked.YAML, "profile", "set", "--file", "-", "--revision", masked.Revision); code != 0 {
		t.Fatalf("profile set: %d %s %s", code, out, errs)
	}
	h.ok(&full, "profile", "get", "--secrets")
	if !strings.Contains(full.YAML, pw) {
		t.Fatal("profile set with hidden secrets lost the password")
	}
}

// A latency test that cannot connect says why: the result and the
// remembered delay carry error_code.
func TestLatencyFailureReason(t *testing.T) {
	h := newHarness(t)
	closed := freePort(t) // nothing listens there
	h.ok(nil, "node", "import", "--text", fmt.Sprintf("socks5://127.0.0.1:%d#dead", closed))
	h.ok(nil, "core", "start")
	var res api.TestResult
	h.ok(&res, "node", "test", "--name", "dead", "--timeout-ms", "3000")
	if len(res.Results) != 1 || res.Results[0].Error == "" || res.Results[0].ErrorCode != api.ReasonDelayRefused {
		t.Fatalf("test result: %+v", res.Results)
	}
	var d api.Delays
	h.ok(&d, "node", "delays")
	if got := d.Delays["dead"]; got.ErrorCode != api.ReasonDelayRefused || got.Error == "" {
		t.Fatalf("remembered delay: %+v", got)
	}
}
