package daemon

import (
	"maps"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
)

// Listeners lists the listeners; passwords are *** unless secrets.
func (s *Service) Listeners(secrets bool) api.ListenerList {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	out := api.ListenerList{Listeners: p.Listeners, SubRules: slices.Sorted(maps.Keys(p.SubRules)), Warnings: p.ListenerWarnings()}
	if out.Listeners == nil {
		out.Listeners = []profile.Listener{}
	}
	if out.SubRules == nil {
		out.SubRules = []string{}
	}
	if !secrets {
		maskListeners(out.Listeners)
	}
	return out
}

// SetListener adds a listener or replaces the one with its name. The
// result's warnings say when it is open to other devices without a
// password.
func (s *Service) SetListener(req api.ListenerSet) (api.Change, error) {
	l := req.Listener
	l.Name, l.Type, l.Listen = strings.TrimSpace(l.Name), strings.ToLower(strings.TrimSpace(l.Type)), strings.TrimSpace(l.Listen)
	if l.Type == "" {
		l.Type = profile.ListenerMixed
	}
	switch {
	case l.Name == "":
		return api.Change{}, errorf(api.CodeBadRequest, "pass the listener's name", "a listener needs a name")
	case l.Listen == "":
		return api.Change{}, errorf(api.CodeBadRequest, "pass an address such as 127.0.0.1:7920 (0.0.0.0:7920 opens it to other devices)", "listener %q needs a listen address", l.Name)
	case !slices.Contains(profile.ListenerTypes, l.Type):
		return api.Change{}, errorf(api.CodeBadRequest, "use "+strings.Join(profile.ListenerTypes, ", "), "unknown listener type %q", l.Type)
	}
	return s.ChangeProfileWithBackup(sum(api.SumListenerSet, "listener %s set on %s", "name", l.Name, "listen", l.Listen), req.DryRun, func(p *profile.Profile) error {
		if err := mergeListenerSecrets([]profile.Listener{l}, p.Listeners); err != nil {
			return err
		}
		if i := slices.IndexFunc(p.Listeners, func(x profile.Listener) bool { return x.Name == l.Name }); i >= 0 {
			p.Listeners[i] = l
		} else {
			p.Listeners = append(p.Listeners, l)
		}
		return nil
	})
}

// RemoveListener removes a listener no rule names any more.
func (s *Service) RemoveListener(req api.ListenerRemove) (api.Change, error) {
	return s.ChangeProfileWithBackup(sum(api.SumListenerRemoved, "listener %s removed", "name", req.Name), req.DryRun, func(p *profile.Profile) error {
		i := slices.IndexFunc(p.Listeners, func(x profile.Listener) bool { return x.Name == req.Name })
		if i < 0 {
			return errorf(api.CodeNotFound, "`linker listener list` shows listeners", "no listener %q", req.Name)
		}
		if refs := inNameRefs(p, req.Name); len(refs) > 0 {
			e := errorf(api.CodeInvalid, "change or remove these rules first", "listener %q is still named by %d rule(s)", req.Name, len(refs))
			e.Details = refs
			return e
		}
		p.Listeners = slices.Delete(p.Listeners, i, i+1)
		return nil
	})
}

// inNameRefs lists the rules (main and sub-rule tables) that name
// listener n with IN-NAME.
func inNameRefs(p *profile.Profile, n string) []string {
	var refs []string
	names := func(line string) bool {
		r, err := profile.ParseRule(line)
		found := false
		if err == nil {
			r.Walk(func(c profile.Rule) { found = found || (c.Type == profile.RuleInboundName && c.Value == n) })
		}
		return found
	}
	for _, line := range p.Rules {
		if names(line) {
			refs = append(refs, "rule "+line)
		}
	}
	for _, t := range slices.Sorted(maps.Keys(p.SubRules)) {
		for _, line := range p.SubRules[t] {
			if names(line) {
				refs = append(refs, "sub-rule table "+t+": "+line)
			}
		}
	}
	return refs
}
