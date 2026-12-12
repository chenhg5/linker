//go:build windows

package cli

import (
	"context"
	"github.com/chenhg5/linker/internal/helperrev"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/dual"
	"github.com/chenhg5/linker/internal/elevation"
	"github.com/chenhg5/linker/internal/version"
)

// inProcessRemote is the "privileged" core on Windows: it runs in the same
// elevated app process, so TUN needs no Helper service. Ping always answers;
// the version is this Linker's, which is what daemon.helperState compares.
type inProcessRemote struct{ core.Core }

var (
	_ core.Stats      = inProcessRemote{}
	_ core.History    = inProcessRemote{}
	_ core.Fetcher    = inProcessRemote{}
	_ core.Downloader = inProcessRemote{}
)

func (r inProcessRemote) Ping(context.Context) error { return nil }

// LinkerVersion and HelperRevision are this process's: the core runs here,
// so helperState never sees it "outdated".
func (r inProcessRemote) LinkerVersion() string { return version.Version }

func (r inProcessRemote) HelperRevision() string { return helperrev.Revision }

// The optional interfaces the daemon and the app use (traffic, requests,
// exit-IP probes, speed tests) are forwarded to the real core; embedding
// core.Core alone would hide them.
func (r inProcessRemote) Totals() (int64, int64, error) {
	if s, ok := r.Core.(core.Stats); ok {
		return s.Totals()
	}
	return 0, 0, core.ErrNotRunning
}

func (r inProcessRemote) Connections() ([]core.Connection, error) {
	if s, ok := r.Core.(core.Stats); ok {
		return s.Connections()
	}
	return nil, core.ErrNotRunning
}

func (r inProcessRemote) CloseConnection(id string) error {
	if s, ok := r.Core.(core.Stats); ok {
		return s.CloseConnection(id)
	}
	return core.ErrNotRunning
}

func (r inProcessRemote) ClosedConnections(since uint64) ([]core.Connection, uint64, error) {
	if h, ok := r.Core.(core.History); ok {
		return h.ClosedConnections(since)
	}
	return nil, since, core.ErrNotRunning
}

func (r inProcessRemote) Fetch(ctx context.Context, outbound, url string) ([]byte, error) {
	if f, ok := r.Core.(core.Fetcher); ok {
		return f.Fetch(ctx, outbound, url)
	}
	return nil, core.ErrNotRunning
}

func (r inProcessRemote) Download(ctx context.Context, outbound, url string, max int64) (int64, time.Duration, error) {
	if d, ok := r.Core.(core.Downloader); ok {
		return d.Download(ctx, outbound, url, max)
	}
	return 0, 0, core.ErrNotRunning
}

// platformRemoteFor is separated from the token check so tests can cover
// both sides of it.
func platformRemoteFor(elevated bool) dual.Remote {
	if !elevated || NewCore == nil {
		return nil
	}
	return inProcessRemote{Core: NewCore()}
}

// platformRemote: only an elevated process can create the TUN interface; an
// ordinary launch reports the helper as missing, which makes the app ask for
// a restart as administrator instead of prompting at login.
func platformRemote(_ core.Core, _ string) dual.Remote {
	return platformRemoteFor(elevation.IsElevated())
}
