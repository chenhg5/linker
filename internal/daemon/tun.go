package daemon

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/elevation"
)

// SetTUN turns enhanced mode on or off. Turning it on installs the Linker
// Helper first when it does not answer and the app can install it (macOS
// shows its administrator password prompt), then saves the profile and
// reloads a running core into the helper.
func (s *Service) SetTUN(req api.TUNRequest) (api.Change, error) {
	if req.Enabled && !req.DryRun {
		s.mu.Lock()
		state := s.helperState()
		s.mu.Unlock()
		switch state {
		case "":
			return api.Change{}, errorf(api.CodeUnsupported, "use the desktop app", "enhanced mode is not available in this build")
		case "missing", "outdated":
			if err := s.InstallHelper(); err != nil {
				return api.Change{}, err
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.prof
	wasRunning := s.core.Running()
	p := s.prof.Clone()
	p.TUN = req.Enabled
	sm := sum(api.SumTUNOff, "enhanced mode off: back to the system proxy")
	if req.Enabled {
		sm = sum(api.SumTUNOn, "enhanced mode on: every app's traffic goes through Linker")
	}
	ch, err := s.apply(p, req.DryRun, sm)
	if prev.TUN && !req.Enabled && !req.DryRun && ch.Applied {
		s.recordNetworkRecovery()
	}
	if err != nil && req.Enabled && !req.DryRun && ch.Applied {
		// Saved, but the core would not start in the helper: go back to
		// normal mode rather than leave the computer without Linker.
		back := prev.Clone()
		back.TUN = false
		if _, rerr := s.apply(back, false, sum(api.SumTUNFallback, "enhanced mode could not start; back to normal mode")); rerr == nil && wasRunning && !s.core.Running() {
			if _, _, cfg, berr := s.build(back); berr == nil && s.pickCore(back) == nil {
				_ = s.startCore(cfg)
				s.reselect()
			}
		}
		s.eventCode("start", sum(api.EvTUNFailed, "enhanced mode could not start (%v); back to normal mode", "error", err))
		hint := "Linker went back to normal mode; `linker event list` and the helper log say more"
		if dnsPortBusy(err) {
			hint = "another program answers DNS on this computer's port 53 (another Linker in enhanced mode, or a VPN or DNS tool): turn its enhanced/TUN mode or DNS server off and try again"
		}
		return api.Change{}, errorf(api.CodeUnavailable, hint, "enhanced mode could not start: %v", err)
	}
	return ch, err
}

// InstallHelper installs or upgrades the Linker Helper and waits until it
// answers.
func (s *Service) InstallHelper() error {
	if s.installHelper == nil {
		hint := "start it from a terminal (see `linker schema` for the helper commands)"
		switch {
		case s.helperSetup.Command != "" && s.helperSetup.Mode == api.HelperSetupRun:
			hint = fmt.Sprintf("run `%s` in a terminal and keep it running, then try again", s.helperSetup.Command)
		case s.helperSetup.Command != "":
			hint = fmt.Sprintf("run `%s` in a terminal, then try again", s.helperSetup.Command)
		case elevation.Supported():
			hint = "start Linker as administrator (the desktop app can restart itself for this), then turn on enhanced mode"
		}
		msg := "the Linker Helper is not running, and this Linker cannot install it itself"
		if elevation.Supported() {
			msg = "enhanced mode needs administrator rights, and this Linker is not elevated"
		}
		return errorf(api.CodeUnsupported, hint, "%s", msg)
	}
	if err := s.installHelper(); err != nil {
		switch {
		case errors.Is(err, elevation.ErrRestarting):
			// The app launched an elevated copy and is quitting; the new one
			// turns enhanced mode on after it starts.
			return reason(errorf(api.CodeUnavailable, "Linker is restarting with administrator rights", "restarting with administrator rights"), api.ReasonAdminRestarting)
		case errors.Is(err, elevation.ErrCancelled):
			return reason(errorf(api.CodeUnavailable, "enhanced mode needs administrator rights; nothing changed", "administrator rights were not granted"), api.ReasonAdminCancelled)
		}
		return errorf(api.CodeUnavailable, "try again; your system asks for the administrator password", "%v", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		state := s.helperState()
		s.mu.Unlock()
		if state == "ready" {
			s.event("start", "Linker Helper installed and answering")
			// A core already running in enhanced mode ran in the old
			// Helper, built for it (url-test in place of Linker's own
			// groups): start it again in the new one.
			s.mu.Lock()
			if s.prof.TUN && s.core.Running() {
				if err := s.reloadLocked("Linker Helper updated", true); err != nil {
					s.mu.Unlock()
					return errorf(api.CodeUnavailable, "turn enhanced mode off and on again", "the Linker Helper was updated, but the core did not start in it: %v", err)
				}
			}
			s.mu.Unlock()
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return actFirst(errorf(api.CodeUnavailable, "check `linker helper status`; reinstalling may help", "the Linker Helper was installed but does not answer"))
}

// dnsPortBusy: enhanced mode failed because its DNS listener's port 53 is
// taken by another program.
func dnsPortBusy(err error) bool {
	m := err.Error()
	return strings.Contains(m, ":53: bind") && strings.Contains(m, "address already in use")
}
