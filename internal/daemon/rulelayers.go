package daemon

import (
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/profile"
)

// Which layer a connection's rule belongs to (GET /v1/requests): the core
// reports the rule a connection matched by its text; the build knows, for
// each of the config's route rules, its text (core.RuleChecker) and the
// profile rule it routes for (compile.Result.RuleOrigin), and so its layer.

// ruleLayers maps rule text to the layer of the first route rule with that
// text (the one the core matches first): "override:<name>", a temporary
// rule's id, "module:<name>" or "sub_rules:<table>" (a sub-rule table's
// rules: fixed, from compile.Result.RuleLayer), "" for the person's own
// rules. layerOf gives the layer of an index of the built profile's rules.
//
// names and origin describe the same rules, one for one; when their counts
// differ (a core that names rules another way), nothing is paired rather
// than the wrong rules.
func ruleLayers(names []string, origin []int, fixed []string, layerOf func(int) string) map[string]string {
	out := map[string]string{}
	if len(names) != len(origin) || (fixed != nil && len(fixed) != len(origin)) {
		return out
	}
	for k, name := range names {
		if name == "" {
			continue
		}
		if _, seen := out[name]; seen {
			continue
		}
		switch {
		case fixed != nil && fixed[k] != "":
			out[name] = fixed[k]
		case origin[k] >= 0:
			out[name] = layerOf(origin[k])
		}
	}
	return out
}

// startCore starts cfg, the config the latest build made, and keeps that
// build's rule layers for the connections it routes. Callers hold s.mu.
//
// A service check needs a core that stays up: a start or reload stops
// it, so its lines do not come back failed (and cached so) mid-reload.
func (s *Service) startCore(cfg []byte) error {
	s.stopUnlockRun()
	// Looked at before the start: a file replaced meanwhile counts as not
	// loaded, at worst one reload too many, never a missed one.
	setFiles := configSetFiles(cfg)
	err := s.startWithGateway(cfg)
	if compile.TUNIPv6Refused(err) {
		// The system would not give the interface its IPv6 address
		// (#372): start without it, as on a system without IPv6.
		if v4, ok, _ := compile.WithoutTUNIPv6(cfg); ok {
			s.tunNoIPv6 = true
			s.event("start", "this computer would not give the enhanced-mode interface an IPv6 address (%s); enhanced mode runs with IPv4 only", err.Error()[strings.Index(err.Error(), "set ipv6 address"):])
			cfg = v4
			err = s.startWithGateway(cfg)
		}
	}
	if err != nil {
		// A start that failed said why; the Helper watch does not repeat
		// it (WatchHelper recovers only a core that ran and was lost).
		s.hrec.seenUp = false
		return err
	}
	s.runSetFiles = setFiles
	s.noteGeoSets(s.builtGeo)
	s.runDeviceFallback = s.builtDeviceFallback
	s.runDeviceNetwork = s.builtDeviceNetwork
	s.deviceFallbackAt = time.Now()
	s.runPending = append([]string(nil), s.builtPending...)
	if len(s.runPending) > 0 && s.ruleKick != nil {
		select { // fetch the missing rule data now, not at the next tick
		case s.ruleKick <- struct{}{}:
		default:
		}
	}
	m := s.builtRules
	s.runRules.Store(&m)
	lines := s.builtRuleLines
	s.runRuleLines.Store(&lines)
	return nil
}

// ruleLines maps rule text to the profile rule line of the first route
// rule with that text (see ruleLayers); rules Linker adds itself have
// none. In rule mode the MATCH rule is the core's final outbound, which
// the core reports as "final".
func ruleLines(names []string, origin []int, rules []profile.Rule, ruleMode bool) map[string]string {
	out := map[string]string{}
	if ruleMode {
		for _, r := range rules {
			if r.Type == profile.RuleMatch {
				out["final"] = r.Line
				break
			}
		}
	}
	if len(names) != len(origin) {
		return out
	}
	for k, name := range names {
		if _, seen := out[name]; seen || name == "" {
			continue
		}
		if i := origin[k]; i >= 0 && i < len(rules) {
			out[name] = rules[i].Line
		}
	}
	return out
}

// lineOfRule is the profile rule line of the running config's rule with
// that text, "" when not known.
func (s *Service) lineOfRule(rule string) string {
	m := s.runRuleLines.Load()
	if m == nil || rule == "" {
		return ""
	}
	return (*m)[rule]
}

// layerOfRule is the layer of the running config's rule with that text,
// "" for the person's own rules or when it is not known.
func (s *Service) layerOfRule(rule string) string {
	m := s.runRules.Load()
	if m == nil || rule == "" {
		return ""
	}
	return (*m)[rule]
}
