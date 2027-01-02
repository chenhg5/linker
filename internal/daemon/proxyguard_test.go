package daemon

import (
	"errors"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/sysproxy"
)

func countNotes(s *Service, code string) (n int) {
	for _, x := range s.Notifications(0).Recent {
		if x.Code == code {
			n++
		}
	}
	return n
}

func countEvents(s *Service, code string) (n int) {
	for _, e := range s.Events(0).Events {
		if e.Code == code {
			n++
		}
	}
	return n
}

// The guard puts Linker's proxy back whether it was turned off or taken
// over, at most proxyReapplyMax times in proxyGuardWindow; then it stops,
// says so once, and waits until the proxy is turned on again.
func TestSystemProxyGuard(t *testing.T) {
	sys := &osProxyState{}
	s, _ := captureService(t, sys)
	on, off := true, false
	if g := s.Settings().SystemProxyGuard; g == nil || *g {
		t.Fatalf("default: %v", g)
	}
	if ch, err := s.PatchSettings(api.SettingsPatch{SystemProxyGuard: &on, DryRun: true}); err != nil || ch.Applied || *s.Settings().SystemProxyGuard {
		t.Fatalf("dry run: %+v %v", ch, err)
	}
	if ch, err := s.PatchSettings(api.SettingsPatch{SystemProxyGuard: &on}); err != nil || !ch.Applied || ch.SummaryCode != api.SumSettingsSaved {
		t.Fatalf("%+v %v", ch, err)
	}
	if _, err := s.PatchSettings(api.SettingsPatch{UpdateReminders: &off}); err != nil || !*s.Settings().SystemProxyGuard {
		t.Fatalf("another setting changed it: %v", err)
	}
	if _, err := s.Start(api.StartRequest{SystemProxy: true}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ours := func() bool { return sys.st.Enabled && sys.st.Server == "127.0.0.1:27995" }
	other := sysproxy.Status{Enabled: true, Server: "127.0.0.1:8888"}
	s.checkSystemProxy(now)
	if countEvents(s, api.EvProxyRestored) != 0 {
		t.Fatal("restored a proxy nobody changed")
	}
	for i, st := range []sysproxy.Status{other, {}, other} {
		sys.st = st
		s.checkSystemProxy(now.Add(time.Duration(i) * time.Minute))
		if !ours() {
			t.Fatalf("change %d: %+v", i, sys.st)
		}
	}
	if n := countEvents(s, api.EvProxyRestored); n != 3 {
		t.Errorf("%d restore events", n)
	}
	if n := countNotes(s, api.EvProxyRestored); n != 1 {
		t.Errorf("%d notifications for restores within an hour, want 1", n)
	}
	sys.st = other
	for i := range 3 {
		s.checkSystemProxy(now.Add(4*time.Minute + time.Duration(i)*time.Second))
	}
	if sys.st.Server != other.Server || s.st.SystemProxy || countEvents(s, api.EvProxyContested) != 1 || countNotes(s, api.EvProxyContested) != 1 {
		t.Fatalf("after 3 in 10 minutes: %+v, linker's %v, %d events", sys.st, s.st.SystemProxy, countEvents(s, api.EvProxyContested))
	}
	if s.proxyMayHaveChanged() {
		t.Error("still looking after giving up")
	}
	// Turned on again: it starts afresh.
	if _, err := s.SetSystemProxy(api.SystemProxyRequest{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	sys.st = other
	if s.checkSystemProxy(now.Add(5 * time.Minute)); !ours() {
		t.Fatalf("turned on again: %+v", sys.st)
	}
	// Changes far apart are no fight.
	for i := range 6 {
		sys.st = other
		if s.checkSystemProxy(now.Add(time.Duration(10+5*i) * time.Minute)); !ours() {
			t.Fatalf("change %d, five minutes apart: %+v", i, sys.st)
		}
	}
	// Turned off in Linker: nothing to guard.
	if _, err := s.SetSystemProxy(api.SystemProxyRequest{}); err != nil {
		t.Fatal(err)
	}
	sys.st = other
	if s.checkSystemProxy(now.Add(2 * time.Hour)); sys.st.Server != other.Server {
		t.Error("took the system proxy although it is off in Linker")
	}
}

// A system proxy that cannot be set is not tried for ever.
func TestSystemProxyGuardGivesUpOnFailures(t *testing.T) {
	sys := &failingProxy{}
	s, _ := captureService(t, &sys.osProxyState)
	s.sys = sys
	s.st.SystemProxyGuard = true
	if _, err := s.Start(api.StartRequest{SystemProxy: true}); err != nil {
		t.Fatal(err)
	}
	sys.err, sys.st = errors.New("no"), sysproxy.Status{}
	tries := sys.tries
	for i := range 10 {
		s.checkSystemProxy(time.Now().Add(time.Duration(i) * proxyGuardEvery))
	}
	if n := sys.tries - tries; n != proxyReapplyMax || countEvents(s, api.EvProxyRestored) != 0 || countEvents(s, api.EvProxyContested) != 1 {
		t.Errorf("%d tries, %d restored, %d given up", n, countEvents(s, api.EvProxyRestored), countEvents(s, api.EvProxyContested))
	}
}

type failingProxy struct {
	osProxyState
	err   error
	tries int
	stamp string
	held  string
}

func (p *failingProxy) Enable(h string, port int) error {
	p.tries++
	if p.err != nil {
		return p.err
	}
	return p.osProxyState.Enable(h, port)
}

func (p *failingProxy) Stamp() string { return p.stamp }

func (p *failingProxy) Held(server string) (sysproxy.Status, error) {
	p.held = server
	return p.Get()
}

// Between the regular checks the guard reads the settings only when
// something wrote them, and not at all when it is off.
func TestSystemProxyGuardLooksOnlyAfterAWrite(t *testing.T) {
	sys := &failingProxy{stamp: "1"}
	s, _ := captureService(t, &sys.osProxyState)
	s.sys = sys
	if _, err := s.Start(api.StartRequest{SystemProxy: true}); err != nil {
		t.Fatal(err)
	}
	if s.proxyMayHaveChanged() {
		t.Error("looks although the guard is off")
	}
	s.st.SystemProxyGuard = true
	if !s.proxyMayHaveChanged() || s.proxyMayHaveChanged() {
		t.Error("want one look at first, then none")
	}
	sys.stamp = "2"
	if !s.proxyMayHaveChanged() || s.proxyMayHaveChanged() {
		t.Error("want one look after a write")
	}
	sys.stamp = ""
	if !s.proxyMayHaveChanged() || !s.proxyMayHaveChanged() {
		t.Error("with nothing that tells, want a look each time")
	}
	if s.checkSystemProxy(time.Now()); sys.held != "127.0.0.1:27995" {
		t.Errorf("held read for %q", sys.held)
	}
}

func TestSystemProxyGuardWithoutSystemProxy(t *testing.T) {
	s, _ := captureService(t, &osProxyState{})
	s.sys = noSystemProxy{}
	s.forgetSystemProxy()
	on, off := true, false
	if s.Settings().SystemProxyGuard != nil {
		t.Error("offered without a system proxy")
	}
	if _, err := s.PatchSettings(api.SettingsPatch{SystemProxyGuard: &on}); err == nil || s.st.SystemProxyGuard {
		t.Error("turned on without a system proxy")
	}
	if _, err := s.PatchSettings(api.SettingsPatch{SystemProxyGuard: &off}); err != nil {
		t.Errorf("turning it off: %v", err)
	}
}
