package daemon

import (
	"net"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/sysproxy"
)

type nopProxy struct{}

func (nopProxy) Enable(string, int) error      { return nil }
func (nopProxy) Disable() error                { return nil }
func (nopProxy) Get() (sysproxy.Status, error) { return sysproxy.Status{}, nil }

type nopCore struct{ core.Core }

func (nopCore) Name() string    { return "nop" }
func (nopCore) Version() string { return "0" }
func (nopCore) Running() bool   { return false }

func TestDefaultProfileAvoidsBusyPort(t *testing.T) {
	// Occupy the first default port if we can; if it is already busy (as on
	// many developer machines) the test still holds.
	if l, err := net.Listen("tcp", "127.0.0.1:7890"); err == nil {
		defer l.Close()
	}
	s, err := New(Config{Home: t.TempDir(), Core: nopCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	if s.prof.Listen == "127.0.0.1:7890" || !strings.HasPrefix(s.prof.Listen, "127.0.0.1:789") {
		t.Fatalf("listen = %s, want a free port in 7891-7899", s.prof.Listen)
	}
}
