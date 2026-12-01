package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/node"
)

// ImportWarning describes a part of a foreign config that was not carried over.
type ImportWarning struct {
	Item   string `json:"item"`
	Reason string `json:"reason"`
}

// FromClash converts a Clash / mihomo config into a Linker profile. Parts
// Linker cannot express are dropped and reported as warnings.
func FromClash(body []byte) (*Profile, []ImportWarning, error) {
	c, err := node.ParseClash(body)
	if err != nil {
		return nil, nil, err
	}
	if len(c.Proxies) == 0 && len(c.ProxyGroups) == 0 {
		return nil, nil, fmt.Errorf("clash config has no proxies or proxy-groups")
	}
	p := Default()
	p.Groups = nil
	p.Rules = nil
	var warns []ImportWarning
	switch strings.ToLower(c.Mode) {
	case "global":
		p.Mode = ModeGlobal
	case "direct":
		p.Mode = ModeDirect
	}
	known := map[string]bool{PolicyDirect: true, PolicyReject: true}
	via := map[string]string{}
	for _, cp := range c.Proxies {
		n, err := node.FromClash(cp)
		if err != nil {
			warns = append(warns, ImportWarning{Item: "proxy " + fmt.Sprint(cp["name"]), Reason: err.Error()})
			continue
		}
		if known[n.Name] {
			warns = append(warns, ImportWarning{Item: "proxy " + n.Name, Reason: "duplicate name"})
			continue
		}
		known[n.Name] = true
		p.Proxies = append(p.Proxies, ProxyEntry{Node: *n})
		if d, _ := cp["dialer-proxy"].(string); d != "" {
			via[n.Name] = d
		}
	}
	for _, g := range c.ProxyGroups {
		name, _ := g["name"].(string)
		if name != "" {
			known[name] = true
		}
	}
	for _, g := range c.ProxyGroups {
		cg := node.ClashProxy(g)
		name := fmt.Sprint(g["name"])
		grp := Group{Name: name}
		switch t := fmt.Sprint(g["type"]); t {
		case "select":
			grp.Type = GroupSelect
		case "url-test":
			grp.Type = GroupURLTest
		case "fallback":
			grp.Type = GroupFallback
		case "load-balance":
			grp.Type = GroupLoadBalance
			switch st, _ := g["strategy"].(string); st {
			case "round-robin":
				grp.Strategy = StrategyRoundRobin
			case "", "consistent-hashing": // Clash's default
				grp.Strategy = StrategyConsistentHashing
			case "sticky-sessions":
				grp.Strategy = StrategyConsistentHashing
				warns = append(warns, ImportWarning{Item: "group " + name, Reason: "sticky-sessions imported as consistent-hashing (by site, not by source and site)"})
			default:
				grp.Strategy = StrategyRoundRobin
				warns = append(warns, ImportWarning{Item: "group " + name, Reason: fmt.Sprintf("strategy %q imported as round-robin", st)})
			}
		default:
			warns = append(warns, ImportWarning{Item: "group " + name, Reason: fmt.Sprintf("type %q imported as select", t)})
			grp.Type = GroupSelect
		}
		if u, ok := g["url"].(string); ok {
			grp.URL = u
		}
		if iv := clashInt(g["interval"]); iv > 0 {
			grp.Interval = fmt.Sprintf("%ds", iv)
		}
		if grp.Type != GroupLoadBalance {
			grp.Tolerance = clashInt(g["tolerance"])
		}
		if f, ok := g["filter"].(string); ok && f != "" {
			grp.Filter = f
		}
		if _, ok := g["use"]; ok {
			warns = append(warns, ImportWarning{Item: "group " + name, Reason: "proxy-providers (use) are not imported; add them as subscriptions"})
		}
		for _, m := range stringList(cg["proxies"]) {
			m = normalizePolicy(m)
			if !known[m] {
				warns = append(warns, ImportWarning{Item: "group " + name, Reason: fmt.Sprintf("member %q dropped (not imported)", m)})
				continue
			}
			grp.Proxies = append(grp.Proxies, m)
		}
		p.Groups = append(p.Groups, grp)
	}
	for _, n := range slices.Sorted(maps.Keys(via)) {
		d := normalizePolicy(via[n])
		if !known[d] || d == PolicyDirect || d == PolicyReject {
			warns = append(warns, ImportWarning{Item: "proxy " + n, Reason: fmt.Sprintf("dialer-proxy %q dropped (not imported)", via[n])})
			continue
		}
		if p.Via == nil {
			p.Via = map[string]string{}
		}
		p.Via[n] = d
	}
	providers := make([]string, 0, len(c.RuleProviders))
	for name := range c.RuleProviders {
		providers = append(providers, name)
	}
	slices.Sort(providers)
	for _, name := range providers {
		rp := c.RuleProviders[name]
		u, _ := rp["url"].(string)
		switch {
		case u == "" || fmt.Sprint(rp["type"]) != "http":
			warns = append(warns, ImportWarning{Item: "rule-provider " + name, Reason: "only http providers with a url are imported"})
			continue
		case fmt.Sprint(rp["format"]) == "mrs":
			warns = append(warns, ImportWarning{Item: "rule-provider " + name, Reason: "mrs lists are not supported; use its yaml or text version"})
			continue
		case strings.ContainsAny(name, ",/\\"):
			warns = append(warns, ImportWarning{Item: "rule-provider " + name, Reason: "a name cannot hold a comma or slash"})
			continue
		}
		rs := RuleSet{Name: name, URL: u, Format: RuleSetList}
		if iv := clashInt(rp["interval"]); iv > 0 {
			rs.Interval = fmt.Sprintf("%ds", iv)
		}
		p.RuleSets = append(p.RuleSets, rs)
	}
	for _, line := range c.Rules {
		r, err := ParseRule(line)
		if err != nil {
			warns = append(warns, ImportWarning{Item: "rule " + line, Reason: err.Error()})
			continue
		}
		if !known[r.Policy] {
			warns = append(warns, ImportWarning{Item: "rule " + line, Reason: fmt.Sprintf("policy %q not imported", r.Policy)})
			continue
		}
		missing := ""
		r.Walk(func(c Rule) {
			if c.Type == RuleRuleSet && missing == "" && !slices.ContainsFunc(p.RuleSets, func(rs RuleSet) bool { return rs.Name == c.Value }) {
				missing = c.Value
			}
		})
		if missing != "" {
			warns = append(warns, ImportWarning{Item: "rule " + line, Reason: fmt.Sprintf("rule-provider %q not imported", missing)})
			continue
		}
		p.Rules = append(p.Rules, r.Line)
	}
	if len(p.Rules) == 0 {
		final := PolicyDirect
		if len(p.Groups) > 0 {
			final = p.Groups[0].Name
		}
		p.Rules = []string{"MATCH," + final}
	}
	return p, warns, nil
}

func clashInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	}
	return 0
}

func stringList(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, fmt.Sprint(it))
	}
	return out
}
