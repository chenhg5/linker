package daemon

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/sysproxy"
)

// bypassProxy records what the system proxy was last set to leave out.
type bypassProxy struct {
	osProxyState
	sets [][]string
}

func (p *bypassProxy) Enable(h string, port int) error { return p.EnableBypassing(h, port, nil) }
func (p *bypassProxy) EnableBypassing(h string, port int, extra []string) error {
	p.sets = append(p.sets, extra)
	return p.osProxyState.Enable(h, port)
}

func TestBypassSettings(t *testing.T) {
	sys := &bypassProxy{}
	s, _ := captureService(t, &sys.osProxyState)
	s.sys = sys
	list := []string{"*.corp.example", " 10.20.0.0/16 ", ""}
	patch := api.SettingsPatch{SystemProxyBypass: &list}
	if ch, err := s.PatchSettings(patch); err != nil || !ch.Applied || ch.Reloaded || len(sys.sets) != 0 {
		t.Fatalf("with the system proxy off: %+v %v, set %v", ch, err, sys.sets)
	}
	want := []string{"*.corp.example", "10.20.0.0/16"}
	if got := s.Settings(); !slices.Equal(*got.SystemProxyBypass, want) || got.TUNExcludeAddress == nil || len(*got.TUNExcludeAddress) != 0 {
		t.Fatalf("GET %v %v", *got.SystemProxyBypass, got.TUNExcludeAddress)
	}
	if _, err := s.Start(api.StartRequest{SystemProxy: true}); err != nil {
		t.Fatal(err)
	}
	if n := len(sys.sets); n == 0 || !slices.Equal(sys.sets[n-1], want) {
		t.Fatalf("started with %v", sys.sets)
	}
	// A change while it is on is set at once, with no reload of the core.
	more := append(want, "nas")
	if ch, err := s.PatchSettings(api.SettingsPatch{SystemProxyBypass: &more}); err != nil || ch.Reloaded || !slices.Equal(sys.sets[len(sys.sets)-1], more) {
		t.Fatalf("%+v %v, set %v", ch, err, sys.sets)
	}
	// The same through the whole profile (an edit, a restored backup).
	p := s.prof.Clone()
	p.SystemProxyBypass = nil
	s.mu.Lock()
	_, err := s.apply(p, false, sum(api.SumSettingsSaved, "settings saved"))
	s.mu.Unlock()
	if err != nil || sys.sets[len(sys.sets)-1] != nil {
		t.Fatalf("%v, set %v", err, sys.sets)
	}
	// An older client's PUT keeps both lists.
	ex := []string{"10.20.0.0/16"}
	if _, err := s.PatchSettings(api.SettingsPatch{SystemProxyBypass: &want, TUNExcludeAddress: &ex}); err != nil {
		t.Fatal(err)
	}
	old := s.Settings()
	old.SystemProxyBypass, old.TUNExcludeAddress = nil, nil
	if _, err := s.SetSettings(old); err != nil || len(s.prof.SystemProxyBypass) != 2 || len(s.prof.TUNExcludeAddress) != 1 {
		t.Fatalf("a PUT without them: %v, %v %v", err, s.prof.SystemProxyBypass, s.prof.TUNExcludeAddress)
	}
}

func TestBypassSettingsRefused(t *testing.T) {
	s := newGroupService(t)
	many := make([]string, profile.MaxBypassEntries+1)
	for i := range many {
		many[i] = fmt.Sprintf("10.1.%d.%d", i/250, i%250)
	}
	for _, c := range []struct {
		patch     api.SettingsPatch
		code, arg string
	}{
		{api.SettingsPatch{TUNExcludeAddress: &[]string{"0.0.0.0/0"}}, api.ReasonTUNExcludeEntry, "0.0.0.0/0"},
		{api.SettingsPatch{TUNExcludeAddress: &[]string{"example.com"}}, api.ReasonTUNExcludeEntry, "example.com"},
		{api.SettingsPatch{TUNExcludeAddress: &many}, api.ReasonBypassTooMany, "201"},
		{api.SettingsPatch{SystemProxyBypass: &[]string{"ok.example", "a;b"}}, api.ReasonProxyBypassEntry, "a;b"},
		{api.SettingsPatch{SystemProxyBypass: &[]string{"*"}}, api.ReasonProxyBypassEntry, "*"},
		{api.SettingsPatch{SystemProxyBypass: &many}, api.ReasonBypassTooMany, "201"},
	} {
		_, err := s.PatchSettings(c.patch)
		var ae *api.Error
		if !errors.As(err, &ae) || ae.Code != api.CodeInvalid || ae.ReasonCode != c.code || ae.ReasonArgs["entry"]+ae.ReasonArgs["count"] != c.arg {
			t.Errorf("%s %s: %v", c.code, c.arg, err)
		}
	}
}

// Where only an administrator may set the system proxy, the Linker Helper
// gets the entries too; one older than Linker sets it without them, and
// Linker says so.
func TestBypassThroughTheHelper(t *testing.T) {
	denied := fmt.Errorf("networksetup: %w", sysproxy.ErrAdminRequired)
	for _, c := range []struct {
		features []string
		call     string
		told     bool
	}{
		{[]string{core.FeatureSystemProxy, core.FeatureSystemProxyBypass}, "true 127.0.0.1:27995 nas", false},
		{[]string{core.FeatureSystemProxy}, "true 127.0.0.1:27995", true},
	} {
		s := newGroupService(t)
		var calls []string
		s.sys = deniedProxy{denied, &sysproxy.Status{}}
		s.core = proxyHelperCore{fakeCore: s.core.(fakeCore), features: c.features, ready: true, calls: &calls}
		s.prof.SystemProxyBypass = []string{"nas"}
		if _, err := s.SetSystemProxy(api.SystemProxyRequest{Enabled: true}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calls, []string{c.call}) {
			t.Errorf("%v: helper asked %v", c.features, calls)
		}
		told := slices.ContainsFunc(s.Events(0).Events, func(e api.Event) bool { return strings.Contains(e.Text, "older than Linker") })
		if told != c.told {
			t.Errorf("%v: told %v", c.features, told)
		}
	}
}
