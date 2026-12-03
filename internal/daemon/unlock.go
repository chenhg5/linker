package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/unlock"
)

// DefaultUnlockListURL is where `linker unlock update` gets the list of
// services by default: this repository's own list on main.
const DefaultUnlockListURL = "https://raw.githubusercontent.com/chenhg5/linker/main/internal/unlock/targets.yaml"

// maxUnlockLines is how many lines one check may cover.
const maxUnlockLines = 100

// unlockState is the service checks' state (unlock.go).
type unlockState struct {
	mu   sync.Mutex // guards list and raw
	list *unlock.List
	raw  []byte // the list's text, to tell whether an update changes it
	// cache holds the results and where the list in use came from.
	cache *unlock.Cache
	// running is held by the check under way: one at a time, so two runs
	// do not double the pace services see.
	running sync.Mutex
	// engine paces the requests; tests set its clock.
	engine unlock.Engine
}

func (s *Service) unlockListPath() string { return filepath.Join(s.home, "unlock-targets.yaml") }

// loadUnlock reads the cache and the list in use: the downloaded one when
// it is there and passes the loader, else the built-in one.
func (s *Service) loadUnlock() {
	u := &s.unlock
	u.cache = unlock.OpenCache(filepath.Join(s.home, "unlock.json"))
	u.list, _ = unlock.Builtin()
	u.raw = unlock.BuiltinYAML()
	if u.cache.Source() == nil {
		return
	}
	if b, err := os.ReadFile(s.unlockListPath()); err == nil {
		if l, err := unlock.Parse(b); err == nil {
			u.list, u.raw = l, b
			return
		}
	}
	u.cache.SetSource(nil) // missing or unreadable: the built-in list is in use
}

// unlockList is the list in use and what to say about it.
func (s *Service) unlockList() (*unlock.List, []byte, api.UnlockList) {
	u := &s.unlock
	u.mu.Lock()
	defer u.mu.Unlock()
	info := api.UnlockList{Source: "builtin"}
	if src := u.cache.Source(); src != nil {
		info = api.UnlockList{Source: listAddress(src.URL), Updated: src.Updated}
	}
	return u.list, u.raw, info
}

// listAddress shows where a list came from: Linker's own address as it
// is, any other down to its host (a path or query may hold a token).
func listAddress(u string) string {
	if u == DefaultUnlockListURL {
		return u
	}
	return MaskURL(u)
}

func (s *Service) unlockSupported() error {
	if s.mobile() {
		return errorf(api.CodeUnsupported, "check services in Linker on a computer", "service checks are not available in the phone app")
	}
	return nil
}

// Unlock is GET /v1/unlock: the services, the list in use and the cached
// results by line.
func (s *Service) Unlock() (api.UnlockState, error) {
	if err := s.unlockSupported(); err != nil {
		return api.UnlockState{}, err
	}
	l, _, info := s.unlockList()
	return api.UnlockState{Targets: l.Info(), List: info, Results: s.unlock.cache.Results()}, nil
}

// CheckUnlock is POST /v1/unlock/check: it asks each chosen service
// through each chosen line whether it works there (design section 5 for
// the pacing and reuse), and returns those lines' results.
func (s *Service) CheckUnlock(ctx context.Context, req api.UnlockCheckRequest) (api.UnlockCheck, error) {
	var out api.UnlockCheck
	if err := s.unlockSupported(); err != nil {
		return out, err
	}
	p, ok := s.core.(core.Prober)
	if !ok {
		return out, errorf(api.CodeUnsupported, "", "this core cannot check services")
	}
	if !s.core.Running() {
		return out, actFirst(errorf(api.CodeUnavailable, "turn Linker on first", "Linker is off"))
	}
	l, _, _ := s.unlockList()
	var targets []*unlock.Target
	for _, id := range req.Targets {
		t := l.Target(id)
		if t == nil {
			return out, errorf(api.CodeNotFound, "`linker unlock list` shows the services", "no service %q", id)
		}
		if !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	if len(targets) == 0 {
		targets = l.Targets
	}
	lines, all, err := s.unlockLines(req)
	if err != nil {
		return out, err
	}
	if len(lines) > maxUnlockLines {
		return out, actFirst(errorf(api.CodeInvalid, fmt.Sprintf("check at most %d at a time: pick --node or a --group", maxUnlockLines),
			"%d lines is more than one check covers (%d)", len(lines), maxUnlockLines))
	}
	if !s.unlock.running.TryLock() {
		return out, errorf(api.CodeUnavailable, "wait for it to finish, then try again", "a service check is already running")
	}
	defer s.unlock.running.Unlock()

	cache := s.unlock.cache
	now := s.now()
	var checks []unlock.Check
	for _, line := range lines {
		for _, t := range targets {
			r, ok := cache.Get(line, t.ID)
			if !unlock.Due(r, ok, now, req.Force) {
				if out.Skipped == nil {
					out.Skipped = map[string][]string{}
				}
				out.Skipped[line] = append(out.Skipped[line], t.ID)
				continue
			}
			checks = append(checks, unlock.Check{Line: line, Target: t})
		}
	}
	e := s.unlock.engine
	e.Prober = p
	if e.Now == nil {
		e.Now = s.now
	}
	out.RateLimited = e.Run(ctx, checks, func(c unlock.Check, r api.UnlockResult) {
		if r.Error != api.UnlockCanceled {
			cache.Put(c.Line, c.Target.ID, r)
		}
	})
	out.Checked = len(checks)
	_ = cache.Save(func(line string) bool { return all[line] })
	out.Results = map[string]map[string]api.UnlockResult{}
	for _, line := range lines {
		for _, t := range targets {
			if r, ok := cache.Get(line, t.ID); ok {
				if out.Results[line] == nil {
					out.Results[line] = map[string]api.UnlockResult{}
				}
				out.Results[line][t.ID] = r
			}
		}
	}
	return out, nil
}

// unlockLines are the lines a check covers: the named nodes, a group's
// members (nested groups followed, DIRECT and REJECT left out), or every
// line; and every line that exists, by name.
func (s *Service) unlockLines(req api.UnlockCheckRequest) ([]string, map[string]bool, error) {
	if len(req.Nodes) > 0 && req.Group != "" {
		return nil, nil, errorf(api.CodeBadRequest, "pass nodes or a group, not both", "both nodes and a group given")
	}
	s.mu.Lock()
	r, err := s.resolve(s.prof)
	s.mu.Unlock()
	if err != nil {
		return nil, nil, errorf(api.CodeInvalid, "", "%v", err)
	}
	all := map[string]bool{}
	var every []string
	for _, n := range r.Nodes {
		all[n.Name] = true
		every = append(every, n.Name)
	}
	switch {
	case len(req.Nodes) > 0:
		var out []string
		for _, n := range req.Nodes {
			if !all[n] {
				return nil, nil, errorf(api.CodeNotFound, "`linker node list` shows the lines", "no line %q", n)
			}
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
		return out, all, nil
	case req.Group != "":
		groups := map[string][]string{}
		for _, g := range r.Groups {
			groups[g.Name] = g.Members
		}
		if _, ok := groups[req.Group]; !ok {
			return nil, nil, errorf(api.CodeNotFound, "`linker group list` shows the groups", "no group %q", req.Group)
		}
		var out []string
		seen := map[string]bool{}
		var walk func(string)
		walk = func(g string) {
			if seen[g] {
				return
			}
			seen[g] = true
			for _, m := range groups[g] {
				switch {
				case all[m] && !slices.Contains(out, m):
					out = append(out, m)
				case groups[m] != nil:
					walk(m)
				}
			}
		}
		walk(req.Group)
		return out, all, nil
	}
	return every, all, nil
}

// UpdateUnlockList is POST /v1/unlock/update: download a list of
// services and switch to it, unless the loader refuses it (the list in
// use stays then, and the error says why).
func (s *Service) UpdateUnlockList(ctx context.Context, req api.UnlockUpdateRequest) (api.UnlockUpdate, error) {
	var out api.UnlockUpdate
	if err := s.unlockSupported(); err != nil {
		return out, err
	}
	raw := req.URL
	if raw == "" {
		raw = DefaultUnlockListURL
		if src := s.unlock.cache.Source(); src != nil {
			raw = src.URL
		}
	}
	if u, err := url.Parse(raw); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return out, errorf(api.CodeBadRequest, "the list's address starts with https://", "not an https address")
	}
	body, err := s.fetchUnlockList(ctx, raw)
	if errors.Is(err, errListTooBig) {
		return out, actFirst(errorf(api.CodeInvalid, "the list in use stays; fix the list or use another address", "the list was refused: %v", err))
	}
	if err != nil {
		return out, errorf(api.CodeUnavailable, "check the address, or try again later", "could not download the list: %s", subError(err, raw))
	}
	l, err := unlock.Parse(body)
	if err != nil {
		return out, actFirst(errorf(api.CodeInvalid, "the list in use stays; fix the list or use another address", "the list was refused: %v", err))
	}
	_, cur, _ := s.unlockList()
	out = api.UnlockUpdate{DryRun: req.DryRun, Changed: !bytes.Equal(cur, body), Targets: l.Info(),
		List: api.UnlockList{Source: listAddress(raw), Updated: s.now().UTC()}}
	if req.DryRun {
		return out, nil
	}
	u := &s.unlock
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := unlock.WriteFile(s.unlockListPath(), body); err != nil {
		return api.UnlockUpdate{}, errorf(api.CodeInternal, "", "could not save the list: %v", err)
	}
	u.list, u.raw = l, body
	u.cache.SetSource(&unlock.ListSource{URL: raw, Updated: out.List.Updated})
	_ = u.cache.Save(nil)
	return out, nil
}

var errListTooBig = fmt.Errorf("the list is larger than %d KB", unlock.MaxListBytes>>10)

// fetchUnlockList downloads a list as rule lists are: directly, then
// through Linker's own proxy; https only, redirects too, at most
// unlock.MaxListBytes.
func (s *Service) fetchUnlockList(ctx context.Context, raw string) ([]byte, error) {
	get := func(c *http.Client) ([]byte, error) {
		client := *c
		client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" {
				return errors.New("redirected to an address that is not https")
			}
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", subscriptionUA)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, httpStatusError{resp.StatusCode, resp.Status}
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, unlock.MaxListBytes+1))
		if err == nil && len(b) > unlock.MaxListBytes {
			return nil, errListTooBig
		}
		return b, err
	}
	body, err := get(s.http)
	if via := s.viaLinker(); err != nil && !errors.Is(err, errListTooBig) && via != nil {
		body, err = get(via)
	}
	return body, err
}
