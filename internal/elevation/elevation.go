// Package elevation tells whether this process holds administrator rights
// and names the two outcomes of asking for them. Windows enhanced mode runs
// the whole app elevated; macOS and Linux use the Linker Helper instead.
package elevation

import "errors"

// ErrCancelled: the person dismissed the UAC prompt; nothing changed.
var ErrCancelled = errors.New("administrator rights were not granted")

// ErrRestarting: an elevated Linker was launched and this one is quitting.
var ErrRestarting = errors.New("restarting with administrator rights")

// ErrUnsupported: this build has no elevated mode (not Windows).
var ErrUnsupported = errors.New("administrator mode is not available here")
