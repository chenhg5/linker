package daemon

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

var groupTypes = []string{profile.GroupSelect, profile.GroupURLTest, profile.GroupFallback, profile.GroupLoadBalance, profile.GroupSmart}

// SetGroup adds a policy group or replaces the one with the same name, so
// agents can build groups (load balancing included) without editing the
// profile YAML. With OldName it renames that group, and what names it
// follows. The profile's checks apply (members must exist, no loops), and
// a recovery point is saved first.
func (s *Service) SetGroup(req api.GroupSet) (api.Change, error) {
	g := req.Group
	g.Name = strings.TrimSpace(g.Name)
	switch {
	case g.Name == "":
		return api.Change{}, errorf(api.CodeBadRequest, "pass the group's name", "a group needs a name")
	case strings.HasPrefix(g.Name, "App: "):
		return api.Change{}, errorf(api.CodeInvalid, "per-app groups are made by `linker app route`", "group names starting with \"App: \" are Linker's")
	case g.Name == "DIRECT" || g.Name == "REJECT":
		return api.Change{}, errorf(api.CodeInvalid, "pick another name", "%s is a built-in policy", g.Name)
	case !slices.Contains(groupTypes, g.Type):
		return api.Change{}, errorf(api.CodeBadRequest, "use "+strings.Join(groupTypes, ", "), "unknown group type %q", g.Type)
	case len(g.Proxies) == 0 && len(g.Use) == 0 && !g.IncludeAll && g.Country == "":
		return api.Change{}, errorf(api.CodeBadRequest, "give proxies, use (subscriptions), include_all or country", "group %q has no members", g.Name)
	case g.Strategy != "" && g.Type != profile.GroupLoadBalance:
		return api.Change{}, errorf(api.CodeBadRequest, "strategy is for load-balance groups", "group %q is %s", g.Name, g.Type)
	}
	if old := strings.TrimSpace(req.OldName); old != "" && old != g.Name {
		return s.renameGroup(old, g, req.DryRun)
	}
	return s.ChangeProfileWithBackup(sum(api.SumGroupSet, "group %s set", "name", g.Name), req.DryRun, func(p *profile.Profile) error {
		if err := notNode(p, g.Name); err != nil {
			return err
		}
		if slices.Contains(g.Proxies, g.Name) {
			return errorf(api.CodeInvalid, "", "group %q cannot contain itself", g.Name)
		}
		if i := slices.IndexFunc(p.Groups, func(x profile.Group) bool { return x.Name == g.Name }); i >= 0 {
			p.Groups[i] = g
		} else {
			p.Groups = append(p.Groups, g)
		}
		return nil
	})
}

// renameGroup replaces group old with g, under g's new name, and points
// what names old at it. Its saved choice (a select group's pick) moves too.
func (s *Service) renameGroup(old string, g profile.Group, dry bool) (api.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	i := slices.IndexFunc(p.Groups, func(x profile.Group) bool { return x.Name == old })
	if i < 0 {
		return api.Change{}, reason(errorf(api.CodeNotFound, "`linker group list` shows groups", "no group %q", old), api.ReasonGroupNotFound, "name", old)
	}
	if strings.HasPrefix(old, "App: ") {
		return api.Change{}, errorf(api.CodeInvalid, "per-app groups are made by `linker app route`", "group %q is Linker's", old)
	}
	if err := groupNameFree(p, g.Name, old); err != nil {
		return api.Change{}, err
	}
	if slices.Contains(g.Proxies, old) || slices.Contains(g.Proxies, g.Name) {
		return api.Change{}, errorf(api.CodeInvalid, "", "group %q cannot contain itself", g.Name)
	}
	p.Groups[i] = g
	renameGroupRefs(p, old, g.Name)
	sm := sum(api.SumGroupRenamed, "group %s renamed to %s", "name", old, "to", g.Name)
	ch, err := s.applyConfig(p, dry, sm, sm.text)
	if err != nil || dry {
		return ch, err
	}
	// The reload kept choices under the old name: move the group's own,
	// live, as the subscription rename does for its nodes.
	if m, ok := s.st.Selected[old]; ok {
		delete(s.st.Selected, old)
		s.st.Selected[g.Name] = m
		if s.core.Running() {
			_ = s.core.Select(g.Name, m)
		}
		s.saveState()
	}
	if s.wantSel != nil {
		if m, ok := s.wantSel[old]; ok {
			delete(s.wantSel, old)
			s.wantSel[g.Name] = m
		}
	}
	return ch, nil
}

// groupNameFree says whether name can be a group's name in p, other than
// group self's own: not a node's name, and not another group's (a
// conflict).
func groupNameFree(p *profile.Profile, name, self string) error {
	if err := notNode(p, name); err != nil {
		return err
	}
	if name != self && slices.ContainsFunc(p.Groups, func(x profile.Group) bool { return x.Name == name }) {
		return errorf(api.CodeConflict, "pick another name", "a group is already named %q", name)
	}
	for _, o := range p.Overrides {
		if o.Groups == nil {
			continue
		}
		for _, x := range append(slices.Clone(o.Groups.Prepend), o.Groups.Append...) {
			if x.Name == name {
				return errorf(api.CodeConflict, "pick another name", "override %s adds a group named %q", o.Name, name)
			}
		}
	}
	return nil
}

// notNode refuses a group name that is a node's.
func notNode(p *profile.Profile, name string) error {
	for _, n := range p.Proxies {
		if n.Name == name {
			return errorf(api.CodeInvalid, "pick another name", "%q is a node", name)
		}
	}
	return nil
}

// renameGroupRefs points what in p names group old at name: what
// renameRefs covers for nodes (group members, rules, sub-rule tables,
// listeners, the global policy, network policies' choices, chains), plus
// the network policies' choices made for the group itself.
func renameGroupRefs(p *profile.Profile, old, name string) {
	renameRefs(p, map[string]string{old: name})
	for i := range p.NetworkPolicies {
		if m, ok := p.NetworkPolicies[i].Select[old]; ok {
			delete(p.NetworkPolicies[i].Select, old)
			p.NetworkPolicies[i].Select[name] = m
		}
	}
	for i := range p.Overrides {
		renameOverrideGroup(&p.Overrides[i], old, name)
	}
}

// renameOverrideGroup points what override o says about group old at
// name: rule policies (prepend, append, and the profile rules it deletes,
// which are renamed too), the groups whose members it changes, members it
// adds or deletes, groups it deletes, the members of groups it adds, and
// chains (via) of the nodes it adds or patches.
func renameOverrideGroup(o *profile.Override, old, name string) {
	ren := func(xs []string) {
		for i, x := range xs {
			if x == old {
				xs[i] = name
			}
		}
	}
	if r := o.Rules; r != nil {
		for _, lines := range [][]string{r.Prepend, r.Append, r.Delete} {
			for i, line := range lines {
				if rule, err := profile.ParseRule(line); err == nil && rule.Policy == old {
					lines[i] = replacePolicy(line, old, name)
				}
			}
		}
	}
	if g := o.Groups; g != nil {
		ren(g.Delete)
		for i := range g.Prepend {
			ren(g.Prepend[i].Proxies)
		}
		for i := range g.Append {
			ren(g.Append[i].Proxies)
		}
		if ops, ok := g.Members[old]; ok {
			delete(g.Members, old)
			g.Members[name] = ops
		}
		for k, ops := range g.Members {
			ren(ops.Prepend)
			ren(ops.Append)
			ren(ops.Delete)
			g.Members[k] = ops
		}
	}
	if n := o.Nodes; n != nil {
		for k, v := range n.Via {
			if v == old {
				n.Via[k] = name
			}
		}
		for i := range n.Patch {
			if n.Patch[i].Via == old {
				n.Patch[i].Via = name
			}
		}
	}
}

// overrideGroupRefs lists what the overrides in p say about group g, each
// naming its override.
func overrideGroupRefs(p *profile.Profile, g string) []string {
	var refs []string
	for _, o := range p.Overrides {
		add := func(format string, args ...any) {
			refs = append(refs, fmt.Sprintf("override %s: ", o.Name)+fmt.Sprintf(format, args...))
		}
		if r := o.Rules; r != nil {
			for _, lines := range [][]string{r.Prepend, r.Append, r.Delete} {
				for _, line := range lines {
					if rule, err := profile.ParseRule(line); err == nil && rule.Policy == g {
						add("rule %s", line)
					}
				}
			}
		}
		if gr := o.Groups; gr != nil {
			if slices.Contains(gr.Delete, g) {
				add("deletes it")
			}
			if _, ok := gr.Members[g]; ok {
				add("changes its members")
			}
			for _, k := range slices.Sorted(maps.Keys(gr.Members)) {
				ops := gr.Members[k]
				if k != g && (slices.Contains(ops.Prepend, g) || slices.Contains(ops.Append, g) || slices.Contains(ops.Delete, g)) {
					add("member of group %s", k)
				}
			}
			for _, x := range append(slices.Clone(gr.Prepend), gr.Append...) {
				if slices.Contains(x.Proxies, g) {
					add("member of group %s", x.Name)
				}
			}
		}
		if n := o.Nodes; n != nil {
			for _, k := range slices.Sorted(maps.Keys(n.Via)) {
				if n.Via[k] == g {
					add("%s goes via it", k)
				}
			}
			for _, pt := range n.Patch {
				if pt.Via == g {
					add("nodes matching %q go via it", pt.Match)
				}
			}
		}
	}
	return refs
}

// GroupConfig returns the profile's policy groups as written, for editing.
func (s *Service) GroupConfig() api.GroupConfigList {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := api.GroupConfigList{Groups: []profile.Group{}, Subscriptions: []string{}}
	for _, g := range s.prof.Clone().Groups {
		if !strings.HasPrefix(g.Name, "App: ") {
			out.Groups = append(out.Groups, g)
		}
	}
	for _, sub := range s.prof.Subscriptions {
		out.Subscriptions = append(out.Subscriptions, sub.Name)
	}
	return out
}

// RemoveGroup removes a policy group nothing refers to any more.
func (s *Service) RemoveGroup(req api.GroupRemove) (api.Change, error) {
	return s.ChangeProfileWithBackup(sum(api.SumGroupRemoved, "group %s removed", "name", req.Name), req.DryRun, func(p *profile.Profile) error {
		i := slices.IndexFunc(p.Groups, func(x profile.Group) bool { return x.Name == req.Name })
		if i < 0 {
			return reason(errorf(api.CodeNotFound, "`linker group list` shows groups", "no group %q", req.Name), api.ReasonGroupNotFound, "name", req.Name)
		}
		if refs := groupRefs(p, req.Name); len(refs) > 0 {
			e := errorf(api.CodeInvalid, "change or remove these first", "group %q is still in use (%d reference(s))", req.Name, len(refs))
			e.Details = refs
			return reason(e, api.ReasonGroupInUse, "name", req.Name, "count", len(refs))
		}
		p.Groups = slices.Delete(p.Groups, i, i+1)
		return nil
	})
}

// groupRefs lists what in p refers to group g by name, overrides
// included (each named).
func groupRefs(p *profile.Profile, g string) []string {
	var refs []string
	for _, o := range p.Groups {
		if o.Name != g && slices.Contains(o.Proxies, g) {
			refs = append(refs, "group "+o.Name)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(p.Via)) {
		if p.Via[k] == g {
			refs = append(refs, fmt.Sprintf("via: %s goes via it", k))
		}
	}
	for _, line := range p.Rules {
		r, err := profile.ParseRule(line)
		if err == nil && r.Policy == g {
			refs = append(refs, "rule "+line)
		}
	}
	refs = append(refs, listenerRefs(p, g)...)
	refs = append(refs, overrideGroupRefs(p, g)...)
	if p.Global == g {
		refs = append(refs, "global policy")
	}
	for _, np := range p.NetworkPolicies {
		if _, ok := np.Select[g]; ok {
			refs = append(refs, "network policy "+np.Name)
		}
	}
	return refs
}

// AddAutoGroup adds an automatic group ("pick the fastest", url-test) to
// the main group, for a profile that has none (an imported Clash config
// often does not). Its members are the main group's lines, taken the way
// the main group takes them: the nodes it lists, and the same
// subscriptions, filter, include_all or country, so lines a subscription
// adds later join it too. It uses the profile's test URL and the default
// interval, goes first in the main group and is not chosen: the line in
// use stays (pinned when no choice was saved, since a select group starts
// on its first member). One Change, with a recovery point first.
func (s *Service) AddAutoGroup(req api.GroupAddAuto) (api.Change, error) {
	base := strings.TrimSpace(req.Name)
	if base == "" {
		base = "Auto"
	}
	if strings.HasPrefix(base, "App: ") {
		return api.Change{}, errorf(api.CodeInvalid, "pick another name", "group names starting with \"App: \" are Linker's")
	}
	// The main group's member in use, read before s.mu (Groups takes it).
	var live string
	if gs, err := s.Groups(); err == nil {
		if i := slices.IndexFunc(gs, func(g core.GroupState) bool { return g.Type == profile.GroupSelect }); i >= 0 {
			live = gs[i].Selected
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	main := mainGroupOf(p)
	if main == "" {
		return api.Change{}, errorf(api.CodeNotFound, "add a select group first (`linker group set`)", "the profile has no main group")
	}
	r, err := s.resolve(p)
	if err != nil {
		return api.Change{}, errorf(api.CodeInvalid, "fix the profile first (`linker profile check`)", "%v", err)
	}
	rg, _ := r.Group(main)
	var lines []string
	for _, m := range rg.Members {
		if g, ok := r.Group(m); ok {
			if g.Type == profile.GroupURLTest || g.Type == profile.GroupSmart {
				return api.Change{}, reason(errorf(api.CodeConflict, "pick it on the Lines page", "%s already has an automatic group, %s", main, m),
					api.ReasonGroupAutoExists, "name", m, "group", main)
			}
			continue
		}
		if _, ok := r.Node(m); ok {
			lines = append(lines, m)
		}
	}
	if len(lines) < 2 {
		return api.Change{}, reason(errorf(api.CodeInvalid, "add lines first", "%s has %d line(s); an automatic group needs at least 2", main, len(lines)),
			api.ReasonGroupFewLines, "group", main, "count", len(lines))
	}
	name := base
	for i := 2; ; i++ {
		_, isGroup := r.Group(name)
		_, isNode := r.Node(name)
		if !isGroup && !isNode && name != profile.PolicyDirect && name != profile.PolicyReject {
			break
		}
		name = fmt.Sprintf("%s %d", base, i)
	}
	mi := slices.IndexFunc(p.Groups, func(g profile.Group) bool { return g.Name == main })
	mg := p.Groups[mi]
	auto := profile.Group{Name: name, Type: profile.GroupURLTest, Use: slices.Clone(mg.Use), Filter: mg.Filter, IncludeAll: mg.IncludeAll, Country: mg.Country}
	for _, m := range mg.Proxies {
		if _, ok := r.Node(m); ok {
			if _, isGroup := r.Group(m); !isGroup {
				auto.Proxies = append(auto.Proxies, m)
			}
		}
	}
	if len(auto.Proxies) == 0 && len(auto.Use) == 0 && !auto.IncludeAll && auto.Country == "" {
		auto.Proxies = lines // lines an override puts in the main group
	}
	p.Groups[mi].Proxies = append([]string{name}, mg.Proxies...)
	p.Groups = slices.Insert(p.Groups, mi+1, auto)
	sm := sum(api.SumGroupAutoAdded, "automatic group %s added to %s", "name", name, "group", main)
	pinned := false
	if !req.DryRun && s.st.Selected[main] == "" {
		cur := live
		if cur == "" && len(rg.Members) > 0 {
			cur = rg.Members[0]
		}
		if cur != "" {
			if s.st.Selected == nil {
				s.st.Selected = map[string]string{}
			}
			s.st.Selected[main] = cur
			pinned = true
		}
	}
	ch, err := s.applyConfig(p, req.DryRun, sm, sm.text)
	if pinned {
		if err != nil || !ch.Applied {
			delete(s.st.Selected, main)
		} else {
			s.saveState()
		}
	}
	return ch, err
}
