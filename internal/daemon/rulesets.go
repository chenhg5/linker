package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/ruleset"
)

// Rule sets fetched from the internet: the profile's rule lists, the
// IP-ASN data its rules use, and the GeoIP / GeoSite data (geoip-cn,
// geosite-apple) the compiler adds. Linker downloads all of them to
// <home>/rulesets and the core loads its copies from there, reloading a
// file in place when it changes: an update cuts no connection. A geo set
// Linker has no copy of yet is downloaded by the core itself; once Linker
// has one it is used from the next reload on, and for as long as it exists
// (a failed update keeps it).

// GeoRuleSetEvery is how often the geo data updates.
var GeoRuleSetEvery = 72 * time.Hour

// maxRuleSetBytes is the largest rule set Linker downloads.
const maxRuleSetBytes = 32 << 20

// ruleSetTarget is one rule set Linker keeps a copy of.
type ruleSetTarget struct {
	key      string // cache key: the rule list's name, or the ASN / geo key
	name     string // the name shown and taken: list name, AS<n>, geoip-cn
	kind     string // list, asn, geoip, geosite
	url      string
	format   string // the profile's format, for lists
	interval string
}

func (t ruleSetTarget) every() time.Duration {
	if d, err := time.ParseDuration(t.interval); err == nil && d > 0 {
		return d
	}
	if t.kind == "geoip" || t.kind == "geosite" {
		return GeoRuleSetEvery
	}
	return RuleListEvery
}

func (s *Service) geoIndexPath() string { return filepath.Join(s.home, "rulesets", "geo.json") }

// geoIndex is every geo set the config has used (tag -> URL): their copies
// are offered to the compiler.
func (s *Service) geoIndex() map[string]string {
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	m := map[string]string{}
	if b, err := os.ReadFile(s.geoIndexPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// noteGeoSets records the geo sets a build used.
func (s *Service) noteGeoSets(sets []compile.GeoSet) {
	s.geoMu.Lock()
	s.geoUsed = slices.Clone(sets)
	s.geoMu.Unlock()
	idx := s.geoIndex()
	added := false
	for _, g := range sets {
		if idx[g.Tag] != g.URL {
			idx[g.Tag], added = g.URL, true
		}
	}
	if !added {
		return
	}
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	b, _ := json.MarshalIndent(idx, "", "  ")
	_ = os.MkdirAll(filepath.Dir(s.geoIndexPath()), 0o700)
	_ = os.WriteFile(s.geoIndexPath(), b, 0o600)
}

// geoTargets are the geo sets the config uses (the last build's), else
// every one recorded.
func (s *Service) geoTargets() []ruleSetTarget {
	s.geoMu.Lock()
	used := slices.Clone(s.geoUsed)
	s.geoMu.Unlock()
	if used == nil {
		for tag, u := range s.geoIndex() {
			used = append(used, compile.GeoSet{Tag: tag, URL: u})
		}
	}
	sort.Slice(used, func(i, j int) bool { return used[i].Tag < used[j].Tag })
	out := make([]ruleSetTarget, 0, len(used))
	for _, g := range used {
		kind := "geosite"
		if strings.HasPrefix(g.Tag, "geoip-") {
			kind = "geoip"
		}
		out = append(out, ruleSetTarget{key: profile.GeoRuleSetName(g.Tag), name: g.Tag, kind: kind, url: g.URL, format: ruleset.FormatBinary})
	}
	return out
}

// ruleSetTargets are all of them: rule lists and ASN data from p, then the
// geo sets. Callers hold s.mu.
func (s *Service) ruleSetTargets(p *profile.Profile) []ruleSetTarget {
	var out []ruleSetTarget
	for _, rs := range p.DownloadRuleSets() {
		t := ruleSetTarget{key: rs.Name, name: rs.Name, kind: "list", url: rs.URL, format: rs.Format, interval: rs.Interval}
		if profile.IsASNRuleSet(rs.Name) {
			t.name, t.kind = "AS"+strings.TrimPrefix(rs.Name, profile.ASNRuleSetPrefix), "asn"
		}
		out = append(out, t)
	}
	return append(out, s.geoTargets()...)
}

// loaded is what the core uses for t now (api.RuleSetInfo.Loaded).
func (s *Service) loaded(t ruleSetTarget) string {
	if _, ok := s.compiledFiles[t.key]; ok {
		return "local"
	}
	if t.kind == "geoip" || t.kind == "geosite" || (t.kind == "list" && t.format != "" && t.format != profile.RuleSetList) {
		return "core"
	}
	return "waiting"
}

// RuleSets lists the downloaded rule sets (GET /v1/rulesets).
func (s *Service) RuleSets() api.RuleSetList {
	s.mu.Lock()
	targets := s.ruleSetTargets(s.prof)
	loaded := make([]string, len(targets))
	for i, t := range targets {
		loaded[i] = s.loaded(t)
	}
	s.mu.Unlock()
	out := api.RuleSetList{RuleSets: make([]api.RuleSetInfo, 0, len(targets))}
	for i, t := range targets {
		m := s.ruleListMeta(t.key)
		info := api.RuleSetInfo{Name: t.name, Kind: t.kind, Source: sourceURL(t.url), Loaded: loaded[i], Format: m.Format,
			UpdatedAt: m.UpdatedAt, TriedAt: m.TriedAt, Error: m.Error, Interval: shortDuration(t.every())}
		if m.Rules > 0 {
			info.Rules = m.Rules
		}
		if m.Format != "" {
			if fi, err := os.Stat(ruleListFile(s.ruleListBase(t.key), m.Format)); err == nil {
				info.Bytes = fi.Size()
			}
		}
		out.RuleSets = append(out.RuleSets, info)
	}
	return out
}

// UpdateRuleSets downloads the named rule sets now (all when none), POST
// /v1/rulesets/update. A copy is replaced only by a download that checks
// out; a failure keeps the copy and records the error. The core is
// reloaded only for a first copy (or a changed format) of a set the
// config uses: changed contents reload in place.
func (s *Service) UpdateRuleSets(ctx context.Context, req api.RuleSetUpdate) (api.RuleSetUpdateResult, error) {
	return s.updateRuleSets(ctx, req.Names, req.DryRun, true)
}

// updateRuleSets is UpdateRuleSets; explicit is false for the background
// updates, which do not reload the core to switch a geo set from the
// core's download to Linker's copy (that waits for the next reload).
func (s *Service) updateRuleSets(ctx context.Context, names []string, dry, explicit bool) (api.RuleSetUpdateResult, error) {
	s.mu.Lock()
	all := s.ruleSetTargets(s.prof)
	s.mu.Unlock()
	var todo []ruleSetTarget
	if len(names) == 0 {
		todo = all
	} else {
		for _, n := range names {
			i := slices.IndexFunc(all, func(t ruleSetTarget) bool { return strings.EqualFold(t.name, n) || t.key == n })
			if i < 0 {
				return api.RuleSetUpdateResult{}, errorf(api.CodeNotFound, "`linker ruleset list` shows the rule sets", "no rule set %q", n)
			}
			if !slices.ContainsFunc(todo, func(t ruleSetTarget) bool { return t.key == all[i].key }) {
				todo = append(todo, all[i])
			}
		}
	}
	out := api.RuleSetUpdateResult{Results: make([]api.RuleSetUpdateItem, 0, len(todo)), Reload: "none", DryRun: dry}
	if dry {
		s.mu.Lock()
		var first []string
		for _, t := range todo {
			out.Results = append(out.Results, api.RuleSetUpdateItem{Name: t.name})
			if s.compiledFiles != nil && s.loaded(t) != "local" {
				first = append(first, t.name)
			}
		}
		s.mu.Unlock()
		if len(first) > 0 && explicit {
			out.Reload = "would_reload"
			out.ReloadReason = reloadReason(first)
		}
		return out, nil
	}
	for _, t := range todo {
		item := api.RuleSetUpdateItem{Name: t.name}
		l, err := s.fetchRuleSet(ctx, t)
		if err == nil {
			item.Changed, err = s.storeRuleList(t.key, l)
		}
		if err == nil {
			if l.Rules > 0 {
				item.Rules = l.Rules
			}
			if fi, serr := os.Stat(ruleListFile(s.ruleListBase(t.key), l.Format)); serr == nil {
				item.Bytes = fi.Size()
			}
			s.event("rules", "rule set %s updated (%s)", t.name, l.Kind)
		} else {
			item.Error = scrubURLs(shortError(err), t.url)
			m := s.ruleListMeta(t.key)
			m.Error, m.TriedAt = item.Error, time.Now().UTC()
			s.saveRuleListMeta(t.key, m)
			s.event("rules", "rule set %s: update failed, the copy from before is kept: %s", t.name, item.Error)
		}
		out.Results = append(out.Results, item)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.ruleSetFiles(s.prof)
	if s.compiledFiles == nil || sameFiles(s.compiledFiles, cur) {
		return out, nil
	}
	var first []string
	for _, t := range all {
		if a, b := s.compiledFiles[t.key], cur[t.key]; a != b && b.Path != "" {
			geo := t.kind == "geoip" || t.kind == "geosite"
			if explicit || !geo {
				first = append(first, t.name)
			}
		}
	}
	if len(first) == 0 {
		return out, nil // new geo copies wait for the next reload
	}
	if _, err := s.apply(s.prof, false, sum(api.SumRuleListsUpdated, "rule lists downloaded")); err != nil {
		return out, err
	}
	out.Reload, out.ReloadReason = "reloaded", reloadReason(first)
	return out, nil
}

func reloadReason(first []string) string {
	return fmt.Sprintf("first copy of %s: the core starts over to load it, which ends open connections; later updates reload in place", strings.Join(first, ", "))
}

// fetchRuleSet downloads t and checks it before anything is replaced: not
// larger than maxRuleSetBytes, a list Linker can read, and for the geo
// data a whole sing-box binary rule set.
func (s *Service) fetchRuleSet(ctx context.Context, t ruleSetTarget) (*ruleset.List, error) {
	body, err := s.downloadAny(ctx, t.url)
	if err != nil {
		return nil, err
	}
	if len(body) >= maxRuleSetBytes {
		return nil, fmt.Errorf("larger than %d MB", maxRuleSetBytes>>20)
	}
	if t.kind == "asn" {
		if _, err := ruleset.ASNPrefixes(body); err != nil {
			return nil, err
		}
	}
	l, err := ruleset.Convert(body)
	if err != nil {
		return nil, err
	}
	if (t.kind == "geoip" || t.kind == "geosite") && l.Kind != "sing-box binary" {
		return nil, fmt.Errorf("not a sing-box binary rule set (%s)", l.Kind)
	}
	return l, nil
}

// dueRuleSets are the rule sets to download now: never downloaded, or
// older than their interval; a failed try waits ten minutes.
func (s *Service) dueRuleSets() []string {
	s.mu.Lock()
	all := s.ruleSetTargets(s.prof)
	s.mu.Unlock()
	var due []string
	now := time.Now()
	for _, t := range all {
		m := s.ruleListMeta(t.key)
		if m.Error != "" && now.Sub(m.TriedAt) < 10*time.Minute {
			continue
		}
		if m.Format == "" || now.Sub(m.UpdatedAt) >= t.every() {
			due = append(due, t.key)
		}
	}
	return due
}

// shortDuration is d without empty units: 72h, 1h30m, 90s.
func shortDuration(d time.Duration) string {
	out := d.String()
	if strings.HasSuffix(out, "m0s") {
		out = strings.TrimSuffix(out, "0s")
	}
	if strings.HasSuffix(out, "h0m") {
		out = strings.TrimSuffix(out, "0m")
	}
	return out
}

// sourceURL is a rule set's address with whatever may be a token masked:
// scheme://host/***/file; no user, port kept, no query.
func sourceURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "***"
	}
	out := u.Scheme + "://" + u.Host
	p := strings.Trim(u.Path, "/")
	if p != "" {
		// The file name is kept when it looks like one; a bare segment
		// may be the token itself.
		file := path.Base(p)
		if !strings.Contains(file, ".") {
			file = "***"
		}
		if strings.Contains(p, "/") {
			out += "/***"
		}
		out += "/" + file
	}
	if u.RawQuery != "" {
		out += "?***"
	}
	return out
}
