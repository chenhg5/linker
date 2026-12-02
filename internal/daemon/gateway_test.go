package daemon

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
)

func TestGatewayNeedsLinuxRoot(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(home+"/profile.yaml", []byte("mode: rule\nlisten: 127.0.0.1:27997\ngateway: {enabled: true}\nrules:\n  - MATCH,DIRECT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := gatewayAllowed
	t.Cleanup(func() { gatewayAllowed = old })
	gatewayAllowed = func() bool { return false }
	var on bool
	s, err := New(Config{Home: home, Core: fakeCore{on: &on}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Start(api.StartRequest{})
	var ae *api.Error
	if !errors.As(err, &ae) || ae.Code != api.CodeUnsupported || !strings.Contains(ae.Suggestion, "OpenWrt") {
		t.Fatalf("got %v", err)
	}
	gatewayAllowed = func() bool { return true }
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatalf("allowed: %v", err)
	}
}
