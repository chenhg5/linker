package daemon

import (
	"testing"

	"github.com/chenhg5/linker/internal/netaudit"
)

// Status says which optional parts work here, so clients can hide the rest.
func TestStatusFeatures(t *testing.T) {
	s, _ := newBackupService(t)
	if got := s.Status().Features.NetworkAudit; got != netaudit.Supported {
		t.Fatalf("features.network_audit = %v, want %v", got, netaudit.Supported)
	}
}
