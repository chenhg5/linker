package daemon

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/update"
	"github.com/chenhg5/linker/internal/version"
)

// UpdateEvery is how often Linker looks for a newer release by itself.
var UpdateEvery = 6 * time.Hour

type updateState struct {
	mu         sync.Mutex
	rel        *update.Release
	checked    time.Time
	err        string
	downloaded string // verified file, ready to install
	busy       bool
}

func (s *Service) updatesDir() string { return filepath.Join(s.home, "updates") }

// UpdateInfo reports what Linker knows about releases, checking GitHub
// first when force is set or the last check is older than UpdateEvery.
func (s *Service) UpdateInfo(ctx context.Context, force bool) api.UpdateInfo {
	info := api.UpdateInfo{Current: version.Version}
	if s.noUpdates != "" {
		info.Disabled = s.noUpdates
		return info
	}
	u := &s.update
	u.mu.Lock()
	due := force || u.checked.IsZero() || time.Since(u.checked) > UpdateEvery
	u.mu.Unlock()
	if due {
		s.checkUpdate(ctx)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	info.CheckedAt, info.Error = u.checked, u.err
	if r := u.rel; r != nil {
		info.Latest, info.Notes, info.URL, info.Published = r.Tag, r.Notes, r.URL, r.Published
		info.Newer = update.Newer(version.Version, r.Tag)
		if name := update.AssetName(r.Tag, runtime.GOOS, runtime.GOARCH); name != "" && r.Assets[name] != "" {
			info.Asset = name
			if u.downloaded != "" && filepath.Base(u.downloaded) == name {
				if _, err := os.Stat(u.downloaded); err == nil {
					info.Downloaded = true
				}
			}
		}
	}
	info.CanInstall = s.installUpdate != nil && info.Asset != ""
	return info
}

func (s *Service) checkUpdate(ctx context.Context) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rel, err := update.Latest(cctx, s.downloadAny, s.updateAPI)
	u := &s.update
	u.mu.Lock()
	defer u.mu.Unlock()
	u.checked = time.Now()
	if err != nil {
		u.err = shortError(err)
		return
	}
	newly := u.rel == nil || u.rel.Tag != rel.Tag
	u.rel, u.err = rel, ""
	if newly && update.Newer(version.Version, rel.Tag) {
		s.eventCode("update", sum(api.EvUpdateAvailable, "Linker %s is out (this is %s)", "version", rel.Tag, "current", version.Version))
	}
}

// DownloadUpdate downloads this computer's file of the latest release and
// verifies it against the release's SHA256SUMS.
func (s *Service) DownloadUpdate(ctx context.Context) (api.UpdateInfo, error) {
	info := s.UpdateInfo(ctx, false)
	switch {
	case info.Disabled != "":
		return info, errorf(api.CodeUnsupported, "", "this build does not update itself: %s", info.Disabled)
	case !info.Newer:
		return info, errorf(api.CodeInvalid, "", "Linker %s is up to date", info.Current)
	case info.Asset == "":
		return info, errorf(api.CodeUnsupported, "download the release yourself: "+info.URL, "the release has no app for this system")
	case info.Downloaded:
		return info, nil
	}
	u := &s.update
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return info, errorf(api.CodeConflict, "wait for the download in progress", "already downloading")
	}
	u.busy = true
	rel := u.rel
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.busy = false; u.mu.Unlock() }()

	sums, err := s.downloadAny(ctx, rel.Assets["SHA256SUMS"])
	if err != nil {
		return info, errorf(api.CodeUnavailable, "try again later", "SHA256SUMS: %v", err)
	}
	want, err := update.Checksum(sums, info.Asset)
	if err != nil {
		return info, errorf(api.CodeInvalid, "", "%v", err)
	}
	// Directly first, then through Linker's own proxy (GitHub's download
	// host is slow or blocked on some networks).
	var path string
	for _, c := range s.updateClients() {
		dctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		path, err = update.Download(dctx, c, rel.Assets[info.Asset], s.updatesDir(), info.Asset, want)
		cancel()
		if err == nil {
			break
		}
	}
	if err != nil {
		return info, errorf(api.CodeUnavailable, "try again later, or download it from "+info.URL, "download: %s", shortError(err))
	}
	u.mu.Lock()
	u.downloaded = path
	u.mu.Unlock()
	s.event("update", "downloaded and verified %s", info.Asset)
	return s.UpdateInfo(ctx, false), nil
}

func (s *Service) updateClients() []*http.Client {
	out := []*http.Client{{Timeout: 15 * time.Minute}}
	if s.core.Running() {
		if host, port, err := s.listenHostPort(); err == nil {
			pu := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(port))}
			out = append(out, &http.Client{Timeout: 15 * time.Minute, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}})
		}
	}
	return out
}

// InstallUpdate installs the downloaded update (the app does this: it
// checks the file, quits, replaces itself and opens again).
func (s *Service) InstallUpdate(ctx context.Context) (api.UpdateInfo, error) {
	info, err := s.DownloadUpdate(ctx)
	if err != nil {
		return info, err
	}
	if s.installUpdate == nil {
		return info, errorf(api.CodeUnsupported, "open the release page and install it yourself: "+info.URL, "this Linker cannot install updates itself")
	}
	s.update.mu.Lock()
	path := s.update.downloaded
	s.update.mu.Unlock()
	s.handOffToHelper()
	s.event("update", "installing %s; Linker restarts", info.Latest)
	if err := s.installUpdate(path); err != nil {
		s.mu.Lock()
		s.st.HelperCore = false // still here: nothing to take over
		s.saveState()
		s.mu.Unlock()
		return info, errorf(api.CodeInternal, "download it from "+info.URL, "install: %v", err)
	}
	return info, nil
}

// PrepareRestart readies Linker to quit and open again (the app's Restart
// button), as for an update: with the Linker Helper, the core moves into
// it and the next Linker takes it over, so the proxy keeps working.
// Without one, Shutdown stops the core and restores the system proxy, and
// the next Linker turns both back on (Resume). CancelRestart undoes it
// when the new Linker could not be started.
func (s *Service) PrepareRestart() {
	s.handOffToHelper()
	s.mu.Lock()
	s.event("restart", "Linker restarts")
	s.mu.Unlock()
}

// CancelRestart: Linker stays, so nothing is left for another to take over.
func (s *Service) CancelRestart() {
	s.mu.Lock()
	s.st.HelperCore = false
	s.saveState()
	s.event("restart", "restart cancelled: the new Linker could not be started")
	s.mu.Unlock()
}

// UpdateLoop checks for releases now and then (the result shows in the app).
func (s *Service) UpdateLoop(ctx context.Context) {
	if s.noUpdates != "" {
		return
	}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute): // let the core come up first
	}
	for {
		s.UpdateInfo(ctx, false)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
