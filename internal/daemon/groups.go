package daemon

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/api"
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

// groupRefs lists what in p refers to group g by name.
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
