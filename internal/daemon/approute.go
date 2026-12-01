package daemon

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

var countryCode = regexp.MustCompile(`^[A-Za-z]{2}$`)

// RouteApp sets how one app's traffic goes, as one profile change: it
// replaces the app's PROCESS-NAME rules (one per process name) and adds
// the automatic group the choice needs, if the profile has none yet.
func (s *Service) RouteApp(req api.AppRoute) (api.Change, error) {
	matches := req.Matches
	if len(matches) == 0 {
		for _, a := range s.Apps().Apps {
			if strings.EqualFold(a.Name, req.Name) {
				matches = a.Matches
			}
		}
	}
	if len(matches) == 0 && req.Name != "" {
		matches = []string{req.Name}
	}
	if len(matches) == 0 {
		return api.Change{}, errorf(api.CodeBadRequest, "pass the app name from `linker app list`", "no app given")
	}
	via := strings.TrimSpace(req.Via)

	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	var policy, added string
	// A specific node: "node:<name>", or a node's exact name.
	if n, ok := strings.CutPrefix(via, "node:"); ok || s.isNode(via) {
		if !ok {
			n = via
		}
		if !s.isNode(n) {
			return api.Change{}, errorf(api.CodeNotFound, "node names: linker node list", "no node %q", n)
		}
		if strings.Contains(n, ",") {
			return api.Change{}, errorf(api.CodeInvalid, "rename the node, or choose its country", "node %q has a comma in its name, which a rule cannot name", n)
		}
		policy, via = n, "node"
	}
	switch strings.ToLower(via) {
	case "node":
	case "follow", "":
	case "direct":
		policy = profile.PolicyDirect
	case "proxy":
		for _, g := range p.Groups {
			if g.Type == profile.GroupSelect {
				policy = g.Name
				break
			}
		}
		if policy == "" {
			return api.Change{}, errorf(api.CodeInvalid, "add a select group, or choose auto or a country", "the profile has no main group")
		}
	case "auto":
		policy, added = ensureAutoGroup(p, "")
	default:
		if !countryCode.MatchString(via) {
			return api.Change{}, errorf(api.CodeBadRequest, "use follow, auto, direct, proxy or a country code such as US", "unknown route %q", via)
		}
		policy, added = ensureAutoGroup(p, strings.ToUpper(via))
	}

	kept := p.Rules[:0]
	for _, line := range p.Rules {
		if r, err := profile.ParseRule(line); err == nil && r.Type == profile.RuleProcessName &&
			slices.ContainsFunc(matches, func(m string) bool { return strings.EqualFold(m, r.Value) }) {
			continue
		}
		kept = append(kept, line)
	}
	p.Rules = kept
	if policy != "" {
		lines := make([]string, 0, len(matches))
		for _, m := range matches {
			lines = append(lines, fmt.Sprintf("%s,%s,%s", profile.RuleProcessName, m, policy))
		}
		p.Rules = append(lines, p.Rules...)
	}
	name := req.Name
	if name == "" {
		name = matches[0]
	}
	summary := fmt.Sprintf("%s follows the home page choice", name)
	if policy != "" {
		summary = fmt.Sprintf("%s goes through %s", name, policy)
	}
	if added != "" {
		summary += fmt.Sprintf(" (new group %q)", added)
	}
	ch, err := s.apply(p, req.DryRun, summary)
	if err == nil && ch.Applied {
		// The app's open connections reconnect on the new route.
		n := s.closeConns(func(c core.Connection) bool {
			base := c.Process[strings.LastIndexAny(c.Process, `/\`)+1:]
			return c.Process != "" && slices.ContainsFunc(matches, func(m string) bool { return strings.EqualFold(m, base) })
		})
		s.event("route", "%s; closed %d of its open connections so they reconnect", summary, n)
	}
	return ch, err
}

// ensureAutoGroup finds the url-test group over every node (country "") or
// over one country's nodes, creating it if needed. It returns the group's
// name and, when it created one, that name again.
func ensureAutoGroup(p *profile.Profile, country string) (name, added string) {
	for _, g := range p.Groups {
		if isAutoGroup(g) && strings.EqualFold(g.Country, country) && (country != "" || g.IncludeAll) {
			return g.Name, ""
		}
	}
	name = "Auto"
	if country != "" {
		name = "Auto " + country
	}
	taken := func(n string) bool {
		return slices.ContainsFunc(p.Groups, func(g profile.Group) bool { return g.Name == n }) ||
			slices.ContainsFunc(p.Proxies, func(e profile.ProxyEntry) bool { return e.Name == n })
	}
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("Auto %s %d", country, i)
		name = strings.Join(strings.Fields(name), " ")
	}
	p.Groups = append(p.Groups, profile.Group{Name: name, Type: profile.GroupSelect, Pick: profile.PickSpeed, IncludeAll: country == "", Country: country})
	return name, name
}

// isAutoGroup: a group that picks its member by itself, over every node
// or one country's nodes (what ensureAutoGroup makes).
func isAutoGroup(g profile.Group) bool {
	return (g.Type == profile.GroupURLTest || g.Pick == profile.PickSpeed) && (g.IncludeAll || g.Country != "")
}

// migrateAutoGroups turns the latency-only automatic groups Linker made
// earlier into speed-picked ones: the lowest latency is often not the
// line that loads pages fastest. It reports whether p changed.
func migrateAutoGroups(p *profile.Profile) bool {
	changed := false
	for i, g := range p.Groups {
		if g.Type == profile.GroupURLTest && g.Pick == "" && (g.IncludeAll || g.Country != "") {
			p.Groups[i].Type, p.Groups[i].Pick = profile.GroupSelect, profile.PickSpeed
			changed = true
		}
	}
	return changed
}

// isNode reports whether name is a node (not a group). Callers hold s.mu.
func (s *Service) isNode(name string) bool {
	if name == "" {
		return false
	}
	r, err := s.resolve(s.prof)
	if err != nil {
		return false
	}
	_, ok := r.Node(name)
	return ok
}

// routeOf names an app's current choice (see api.AppInfo.Route).
func routeOf(p *profile.Profile, policy string, isNode func(string) bool) string {
	if policy == "" {
		return "follow"
	}
	if isNode(policy) {
		return "node:" + policy
	}
	if policy == profile.PolicyDirect {
		return "direct"
	}
	for _, g := range p.Groups {
		if g.Name != policy {
			continue
		}
		switch {
		case isAutoGroup(g) && g.Country != "":
			return strings.ToUpper(g.Country)
		case isAutoGroup(g):
			return "auto"
		case g.Type == profile.GroupSelect:
			for _, first := range p.Groups {
				if first.Type == profile.GroupSelect {
					if first.Name == policy {
						return "proxy"
					}
					break
				}
			}
		}
	}
	return "custom"
}
