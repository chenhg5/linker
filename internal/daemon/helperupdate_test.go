package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/helperrev"
)

// swapHelperCore runs in a Linker Helper of revision *rev. Installing a
// new Helper replaces the process: the core that ran in the old one stops.
type swapHelperCore struct {
	fakeCore
	rev    *string
	starts *int
	fail   *error
}

func (swapHelperCore) UseRemote(bool) error             { return nil }
func (swapHelperCore) Remoted() bool                    { return true }
func (swapHelperCore) HelperReady(context.Context) bool { return true }
func (c swapHelperCore) HelperRevision() string         { return *c.rev }
func (c swapHelperCore) Start(b []byte) error {
	if *c.fail != nil {
		return *c.fail
	}
	*c.starts++
	return c.fakeCore.Start(b)
}

type swapHelper struct {
	s      *Service
	on     *bool
	rev    *string
	starts *int
	fail   *error
}

func newSwapHelper(t *testing.T, tun bool) swapHelper {
	t.Helper()
	home := t.TempDir()
	prof := groupProfile
	if tun {
		prof += "tun: true\n"
	}
	if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(prof), 0o600); err != nil {
		t.Fatal(err)
	}
	h := swapHelper{on: new(bool), rev: new(string), starts: new(int), fail: new(error)}
	*h.rev = "old"
	c := swapHelperCore{fakeCore: fakeCore{on: h.on}, rev: h.rev, starts: h.starts, fail: h.fail}
	install := func() error {
		*h.on = false // the old Helper's core went with it
		*h.rev = helperrev.Revision
		return nil
	}
	s, err := New(Config{Home: home, Core: c, SystemProxy: nopProxy{}, InstallHelper: install})
	if err != nil {
		t.Fatal(err)
	}
	h.s = s
	return h
}

// A Helper of another Linker release but the same revision is ready: an
// app-only release does not ask for a Helper update.
func TestHelperRevisionDecides(t *testing.T) {
	h := newSwapHelper(t, true)
	*h.rev = helperrev.Revision
	if st := h.s.Status(); st.Helper != "ready" {
		t.Fatalf("same revision: helper %q", st.Helper)
	}
	*h.rev = ""
	if st := h.s.Status(); st.Helper != "outdated" {
		t.Fatalf("a Helper from before revisions: helper %q", st.Helper)
	}
}

// Connected in enhanced mode, the Helper is updated: Linker connects again
// in the new Helper.
func TestHelperUpdateReconnects(t *testing.T) {
	h := newSwapHelper(t, true)
	if _, err := h.s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	before := *h.starts
	if err := h.s.InstallHelper(); err != nil {
		t.Fatal(err)
	}
	if !*h.on || *h.starts != before+1 {
		t.Fatalf("not connected again: running %v, starts %d → %d", *h.on, before, *h.starts)
	}
	if st := h.s.Status(); !st.Running || st.Helper != "ready" {
		t.Fatalf("status: running %v helper %q", st.Running, st.Helper)
	}
}

// Not connected before: updating the Helper does not connect.
func TestHelperUpdateStaysOff(t *testing.T) {
	h := newSwapHelper(t, true)
	if err := h.s.InstallHelper(); err != nil {
		t.Fatal(err)
	}
	if *h.on || *h.starts != 0 {
		t.Fatalf("connected although Linker was off: starts %d", *h.starts)
	}
}

// Connecting again fails: InstallHelper says so, and a notification tells
// the person (not a silent "not connected").
func TestHelperUpdateReconnectFails(t *testing.T) {
	h := newSwapHelper(t, true)
	if _, err := h.s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	*h.fail = errors.New("listen tcp 127.0.0.1:7890: bind: address already in use")
	err := h.s.InstallHelper()
	if err == nil || !strings.Contains(err.Error(), "could not connect again") {
		t.Fatalf("error %v", err)
	}
	found := false
	for _, n := range h.s.Notifications(0).Recent {
		found = found || n.Code == api.EvHelperReconnect
	}
	if !found {
		t.Fatal("no notification about the failed reconnect")
	}
}

// Turning enhanced mode on with an outdated Helper, while connected in
// normal mode through it: the Helper is updated and Linker ends up
// connected in enhanced mode.
func TestSetTUNWithOutdatedHelperStaysConnected(t *testing.T) {
	h := newSwapHelper(t, false)
	if _, err := h.s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.s.SetTUN(api.TUNRequest{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if st := h.s.Status(); !st.Running || !st.TUN || st.Helper != "ready" {
		t.Fatalf("status: running %v tun %v helper %q", st.Running, st.TUN, st.Helper)
	}
}
