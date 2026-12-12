package appshell

import (
	"errors"
	"fmt"

	"github.com/chenhg5/linker/internal/elevation"
)

// SMAppService states of the Linker Helper the app bundles (macOS 13+).
const (
	HelperUnavailable      = "unavailable"       // older macOS, or not a macOS app with cgo
	HelperNotRegistered    = "not_registered"    // registering is the next step
	HelperEnabled          = "enabled"           // launchd runs it from the app bundle
	HelperRequiresApproval = "requires_approval" // System Settings › Login Items & Extensions
	HelperNotFound         = "not_found"         // the app bundle has no (valid) Helper plist
)

// HelperService is SMAppService.daemon for the bundled Helper plist.
type HelperService interface {
	Status() string
	Register() error
	OpenSettings()
}

// HelperInstall installs or updates the Linker Helper on macOS: the
// bundled one registered with SMAppService where it can be (it updates
// with the app; no password), the password install otherwise.
type HelperInstall struct {
	// Service is the bundled Helper; nil where SMAppService is not
	// available (the password install is used).
	Service HelperService
	// Legacy is the password install (`linker helper install` as root).
	Legacy func() error
	// Restart asks the running bundled Helper to restart into the build
	// now in the app (after an update). nil errors and refusals pass up.
	Restart func() error
	// Logf says which way was taken, and why.
	Logf func(string, ...any)
}

// ErrHelperNotAnswering is what Restart returns when no Helper answers
// (launchd is starting it): nothing to restart, the daemon waits for it.
var ErrHelperNotAnswering = errors.New("the Linker Helper does not answer")

// Install registers, approves, restarts or falls back, by the bundled
// Helper's state:
//
//   - unavailable or not found: the password install;
//   - not registered: register it (refused for another reason than
//     approval: the password install, logged); then as below;
//   - requires approval: open System Settings and say so
//     (elevation.ErrApprovalNeeded);
//   - enabled: ask the running Helper to restart into this build (an
//     update); if none answers launchd is starting it.
func (h HelperInstall) Install() error {
	st := HelperUnavailable
	if h.Service != nil {
		st = h.Service.Status()
	}
	switch st {
	case HelperNotRegistered:
		// Registering answers an error when the person must approve it
		// first ("Operation not permitted"): the state after says which.
		err := h.Service.Register()
		st = h.Service.Status()
		if err != nil && st != HelperRequiresApproval && st != HelperEnabled {
			h.logf("linker: registering the Linker Helper with SMAppService failed (%v); installing it with the administrator password instead", err)
			return h.Legacy()
		}
		h.logf("linker: Linker Helper registered with SMAppService (%s)", st)
		switch st {
		case HelperEnabled:
			return nil // launchd starts it; it replaces a Helper installed the old way
		case HelperRequiresApproval:
			h.Service.OpenSettings()
			return elevation.ErrApprovalNeeded
		}
		h.logf("linker: the registered Linker Helper is %s; installing it with the administrator password instead", st)
		return h.Legacy()
	case HelperRequiresApproval:
		h.Service.OpenSettings()
		return elevation.ErrApprovalNeeded
	case HelperEnabled:
		if h.Restart == nil {
			return nil
		}
		if err := h.Restart(); err != nil && !errors.Is(err, ErrHelperNotAnswering) {
			return fmt.Errorf("restarting the Linker Helper: %w", err)
		}
		return nil
	case HelperNotFound:
		h.logf("linker: this app has no Linker Helper for SMAppService (or macOS refuses its signature); installing it with the administrator password")
	}
	return h.Legacy()
}

func (h HelperInstall) logf(f string, a ...any) {
	if h.Logf != nil {
		h.Logf(f, a...)
	}
}
