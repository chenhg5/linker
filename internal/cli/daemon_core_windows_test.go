//go:build windows

package cli

import (
	"context"
	"github.com/chenhg5/linker/internal/helperrev"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/dual"
)

type fakeCore struct{}

func (fakeCore) Name() string                       { return "fake" }
func (fakeCore) Version() string                    { return "1" }
func (fakeCore) Check([]byte) error                 { return nil }
func (fakeCore) Start([]byte) error                 { return nil }
func (fakeCore) Stop() error                        { return nil }
func (fakeCore) Running() bool                      { return false }
func (fakeCore) Groups() ([]core.GroupState, error) { return nil, nil }
func (fakeCore) Select(string, string) error        { return nil }
func (fakeCore) Test(context.Context, []string, string, time.Duration) ([]core.Delay, error) {
	return nil, nil
}

func TestPlatformRemoteElevation(t *testing.T) {
	old := NewCore
	defer func() { NewCore = old }()
	NewCore = func() core.Core { return fakeCore{} }

	if r := platformRemoteFor(false); r != nil {
		t.Fatalf("an ordinary launch got a privileged core: %T", r)
	}
	r := platformRemoteFor(true)
	if r == nil {
		t.Fatal("an elevated launch has no privileged core")
	}
	if err := r.Ping(context.Background()); err != nil {
		t.Fatalf("in-process core does not answer: %v", err)
	}
	v, ok := r.(interface{ HelperRevision() string })
	if !ok {
		t.Fatal("in-process core reports no Helper revision")
	}
	if v.HelperRevision() != helperrev.Revision {
		t.Fatalf("helper revision = %q, want %q", v.HelperRevision(), helperrev.Revision)
	}
	d := dual.New(fakeCore{}, r)
	if got := d.HelperRevision(); got != helperrev.Revision {
		t.Fatalf("dual helper revision = %q; helperState would report outdated", got)
	}
	if !d.HelperReady(context.Background()) {
		t.Fatal("dual does not see the elevated core as ready")
	}

	NewCore = nil
	if r := platformRemoteFor(true); r != nil {
		t.Fatalf("elevated launch without a constructor got %T", r)
	}
}
