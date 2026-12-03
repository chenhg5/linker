package daemon

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

// headersKey is the patch field whose values may hold credentials (an
// Authorization header, a token): masked like secrets.
const headersKey = "transport.headers"

// maskOverride hides an override's secrets in place: the secrets of the
// nodes it adds, and transport.headers values in its patches. o must be a
// copy (its slices and maps are changed).
func maskOverride(o *profile.Override) {
	if o.Nodes == nil {
		return
	}
	for i, e := range o.Nodes.Add {
		if e.URI != "" {
			o.Nodes.Add[i].URI = maskURI(e.URI)
			continue
		}
		o.Nodes.Add[i].Node = e.Node.Redacted()
		if t := o.Nodes.Add[i].Node.Transport; t != nil && len(t.Headers) > 0 {
			tc := *t
			tc.Headers = maskHeaders(t.Headers)
			o.Nodes.Add[i].Node.Transport = &tc
		}
	}
	for i, pt := range o.Nodes.Patch {
		h, ok := pt.Set[headersKey]
		if !ok {
			continue
		}
		set := maps.Clone(pt.Set)
		set[headersKey] = maskHeaders(toStringMap(h))
		o.Nodes.Patch[i].Set = set
	}
}

func maskHeaders(h map[string]string) map[string]string {
	out := map[string]string{}
	for k := range h {
		out[k] = secretPlaceholder
	}
	return out
}

func toStringMap(v any) map[string]string {
	out := map[string]string{}
	switch x := v.(type) {
	case map[string]string:
		return x
	case map[string]any:
		for k, e := range x {
			out[k] = fmt.Sprint(e)
		}
	}
	return out
}

// mergeOverrideSecrets puts saved secrets back where o (as shown without
// secrets) has placeholders: in the nodes it adds (by node name) and in
// transport.headers values (by patch match and header name), from the
// saved override of the same name. A placeholder with nothing to keep is
// an error.
func mergeOverrideSecrets(o *profile.Override, cur []profile.Override) error {
	if o.Nodes == nil {
		return nil
	}
	var saved *profile.Override
	for i := range cur {
		if cur[i].Name == o.Name {
			saved = &cur[i]
		}
	}
	var savedAdd []profile.ProxyEntry
	if saved != nil && saved.Nodes != nil {
		savedAdd = saved.Nodes.Add
	}
	if err := mergeEntrySecrets(o.Nodes.Add, savedAdd); err != nil {
		return err
	}
	for i, pt := range o.Nodes.Patch {
		h, ok := pt.Set[headersKey]
		if !ok {
			continue
		}
		hs := toStringMap(h)
		masked := false
		for _, v := range hs {
			masked = masked || v == secretPlaceholder
		}
		if !masked {
			continue
		}
		var old map[string]string
		if saved != nil && saved.Nodes != nil {
			for _, sp := range saved.Nodes.Patch {
				if sp.Match == pt.Match {
					if v, ok := sp.Set[headersKey]; ok {
						old = toStringMap(v)
					}
				}
			}
		}
		out := map[string]any{}
		for k, v := range hs {
			if v == secretPlaceholder {
				ov, ok := old[k]
				if !ok {
					return placeholderErr(o.Name, "header "+k+" of the patch for "+pt.Match+" has no saved value; give the value")
				}
				v = ov
			}
			out[k] = v
		}
		set := maps.Clone(pt.Set)
		set[headersKey] = out
		o.Nodes.Patch[i].Set = set
	}
	return nil
}

// overrideCopy is a deep copy of an override.
func overrideCopy(o profile.Override) profile.Override {
	p := &profile.Profile{Overrides: []profile.Override{o}}
	return p.Clone().Overrides[0]
}

// overrideState resolves p as the daemon does (the overrides' groups and
// rules applied, no layers): the result, the rules with the overrides
// applied, and every override warning. Callers hold s.mu.
func (s *Service) overrideState(p *profile.Profile) (*profile.Resolved, []string, []profile.OverrideWarning, error) {
	applied, owner, warns := p.WithOverrideRoutes()
	warns = append(warns, owner.Clashes...)
	r, err := s.resolve(applied)
	if err != nil {
		return nil, nil, warns, err
	}
	return r, applied.Rules, append(warns, r.OverrideWarnings...), nil
}

// Overrides lists the profile's overrides with how they apply.
func (s *Service) Overrides(secrets bool) api.OverrideList {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := api.OverrideList{Overrides: []api.OverrideInfo{}, PatchFields: profile.PatchFields()}
	_, _, warns, _ := s.overrideState(s.prof)
	subs := map[string]bool{}
	for _, sub := range s.prof.Subscriptions {
		subs[sub.Name] = true
	}
	for _, o := range s.prof.Overrides {
		c := overrideCopy(o)
		if !secrets {
			maskOverride(&c)
		}
		info := api.OverrideInfo{Override: c, Active: o.On() && (o.Scope == profile.OverrideScopeAll || subs[o.Subscription()])}
		for _, w := range warns {
			if w.Override == o.Name {
				info.Warnings = append(info.Warnings, w)
			}
		}
		out.Overrides = append(out.Overrides, info)
	}
	return out
}

// changeOverrides changes the profile's overrides with fn, as a profile
// change with a recovery point, and says what it does.
func (s *Service) changeOverrides(sm summary, dry bool, fn func(p *profile.Profile) error) (api.OverrideChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	if err := fn(p); err != nil {
		return api.OverrideChange{}, err
	}
	before, beforeRules, _, _ := s.overrideState(s.prof)
	after, afterRules, warns, err := s.overrideState(p)
	var diff api.OverrideDiff
	if err == nil && before != nil {
		diff = overrideDiff(before, after, beforeRules, afterRules)
	}
	diff.Warnings = warns
	ch, err := s.applyConfig(p, dry, sm, sm.text)
	if err != nil {
		return api.OverrideChange{}, err
	}
	return api.OverrideChange{Change: ch, Diff: diff}, nil
}

func overrideIndex(p *profile.Profile, name string) int {
	return slices.IndexFunc(p.Overrides, func(o profile.Override) bool { return o.Name == name })
}

func noOverride(name string) error {
	return errorf(api.CodeNotFound, "`linker override list` shows them", "no override %q", name)
}

// SetOverride adds an override, or replaces the one with the same name in
// place. Secrets shown as placeholders keep their saved values.
func (s *Service) SetOverride(req api.OverrideSet) (api.OverrideChange, error) {
	o := req.Override
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		return api.OverrideChange{}, errorf(api.CodeBadRequest, "give the override a name", "an override needs a name")
	}
	if o.Scope == "" {
		o.Scope = profile.OverrideScopeAll
	}
	return s.changeOverrides(sum(api.SumOverrideSet, "override %s saved", "name", o.Name), req.DryRun, func(p *profile.Profile) error {
		if err := mergeOverrideSecrets(&o, p.Overrides); err != nil {
			return err
		}
		if i := overrideIndex(p, o.Name); i >= 0 {
			p.Overrides[i] = o
		} else {
			p.Overrides = append(p.Overrides, o)
		}
		return nil
	})
}

// RemoveOverride removes an override.
func (s *Service) RemoveOverride(req api.OverrideName) (api.OverrideChange, error) {
	return s.changeOverrides(sum(api.SumOverrideRemoved, "override %s removed", "name", req.Name), req.DryRun, func(p *profile.Profile) error {
		i := overrideIndex(p, req.Name)
		if i < 0 {
			return noOverride(req.Name)
		}
		p.Overrides = slices.Delete(p.Overrides, i, i+1)
		return nil
	})
}

// EnableOverride switches an override on or off.
func (s *Service) EnableOverride(req api.OverrideEnable) (api.OverrideChange, error) {
	sm := sum(api.SumOverrideDisabled, "override %s switched off", "name", req.Name)
	if req.Enabled {
		sm = sum(api.SumOverrideEnabled, "override %s switched on", "name", req.Name)
	}
	return s.changeOverrides(sm, req.DryRun, func(p *profile.Profile) error {
		i := overrideIndex(p, req.Name)
		if i < 0 {
			return noOverride(req.Name)
		}
		if req.Enabled {
			p.Overrides[i].Enabled = nil // on is the default
		} else {
			off := false
			p.Overrides[i].Enabled = &off
		}
		return nil
	})
}

// MoveOverride puts an override at another position (overrides apply in
// order).
func (s *Service) MoveOverride(req api.OverrideMove) (api.OverrideChange, error) {
	return s.changeOverrides(sum(api.SumOverrideMoved, "override %s moved to %d", "name", req.Name, "to", req.To), req.DryRun, func(p *profile.Profile) error {
		i := overrideIndex(p, req.Name)
		if i < 0 {
			return noOverride(req.Name)
		}
		if req.To < 0 || req.To >= len(p.Overrides) {
			return errorf(api.CodeBadRequest, fmt.Sprintf("give a position from 0 to %d", len(p.Overrides)-1), "position %d is out of range", req.To)
		}
		o := p.Overrides[i]
		p.Overrides = slices.Insert(slices.Delete(p.Overrides, i, i+1), req.To, o)
		return nil
	})
}

// overrideDiff compares two resolved profiles: nodes (field by field,
// secrets masked), groups and members, and rules.
func overrideDiff(before, after *profile.Resolved, beforeRules, afterRules []string) api.OverrideDiff {
	var d api.OverrideDiff
	old := map[string]node.Node{}
	for _, n := range before.Nodes {
		old[n.Name] = n
	}
	seen := map[string]bool{}
	for _, n := range after.Nodes {
		seen[n.Name] = true
		o, ok := old[n.Name]
		if !ok {
			d.Nodes.Added = append(d.Nodes.Added, n.Name)
			if n.TLS != nil && n.TLS.Insecure {
				d.Insecure = append(d.Insecure, n.Name)
			}
			continue
		}
		a, b := flatNode(o), flatNode(n)
		for _, k := range slices.Sorted(maps.Keys(unionKeys(a, b))) {
			if a[k] != b[k] {
				d.Nodes.Changed = append(d.Nodes.Changed, api.NodeChange{Name: n.Name, Field: k, From: a[k], To: b[k]})
			}
		}
		if n.TLS != nil && n.TLS.Insecure && (o.TLS == nil || !o.TLS.Insecure) {
			d.Insecure = append(d.Insecure, n.Name)
		}
	}
	for _, n := range before.Nodes {
		if !seen[n.Name] {
			d.Nodes.Removed = append(d.Nodes.Removed, n.Name)
		}
	}
	if chains := diffChains(before.Chains, after.Chains); len(chains) > 0 {
		d.Nodes.Changed = append(d.Nodes.Changed, chains...)
	}

	oldG := map[string][]string{}
	for _, g := range before.Groups {
		oldG[g.Name] = g.Members
	}
	newG := map[string]bool{}
	for _, g := range after.Groups {
		newG[g.Name] = true
		om, ok := oldG[g.Name]
		if !ok {
			d.Groups.Added = append(d.Groups.Added, g.Name)
			continue
		}
		var add, rem []string
		for _, m := range g.Members {
			if !slices.Contains(om, m) {
				add = append(add, m)
			}
		}
		for _, m := range om {
			if !slices.Contains(g.Members, m) {
				rem = append(rem, m)
			}
		}
		if len(add) > 0 || len(rem) > 0 {
			d.Groups.Members = append(d.Groups.Members, api.GroupMembers{Group: g.Name, Added: add, Removed: rem})
		}
	}
	for _, g := range before.Groups {
		if !newG[g.Name] {
			d.Groups.Removed = append(d.Groups.Removed, g.Name)
		}
	}

	// Rules, as a multiset of normalised lines.
	left := map[string]int{}
	for _, l := range beforeRules {
		left[profile.RuleKey(l)]++
	}
	for i, l := range afterRules {
		k := profile.RuleKey(l)
		if left[k] > 0 {
			left[k]--
			continue
		}
		d.Rules.Added = append(d.Rules.Added, api.RuleAt{Line: l, At: i})
	}
	right := map[string]int{}
	for _, l := range afterRules {
		right[profile.RuleKey(l)]++
	}
	for _, l := range beforeRules {
		k := profile.RuleKey(l)
		if right[k] > 0 {
			right[k]--
			continue
		}
		d.Rules.Removed = append(d.Rules.Removed, l)
	}
	return d
}

func unionKeys(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

func diffChains(a, b map[string]string) []api.NodeChange {
	var out []api.NodeChange
	for _, n := range slices.Sorted(maps.Keys(unionKeys(a, b))) {
		if a[n] != b[n] {
			out = append(out, api.NodeChange{Name: n, Field: "via", From: a[n], To: b[n]})
		}
	}
	return out
}

// flatNode is a node's fields as dotted keys and string values, secrets
// and transport.headers values masked.
func flatNode(n node.Node) map[string]string {
	n = n.Redacted()
	if n.Transport != nil && len(n.Transport.Headers) > 0 {
		t := *n.Transport
		t.Headers = maskHeaders(t.Headers)
		n.Transport = &t
	}
	b, _ := json.Marshal(n)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	out := map[string]string{}
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				p := k
				if prefix != "" {
					p = prefix + "." + k
				}
				walk(p, e)
			}
		default:
			b, _ := json.Marshal(x)
			out[prefix] = strings.Trim(string(b), `"`)
		}
	}
	walk("", m)
	return out
}
