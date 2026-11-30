package daemon

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/linker/internal/api"
)

// SetNickname gives a node a display name (empty removes it). Only the
// profile file changes: the running core is not reloaded, so connections
// stay up.
func (s *Service) SetNickname(req api.Nickname) (api.Change, error) {
	nick := strings.Join(strings.Fields(req.Nickname), " ")
	if utf8.RuneCountInString(nick) > 40 {
		return api.Change{}, errorf(api.CodeBadRequest, "use at most 40 characters", "nickname too long")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.resolve(s.prof)
	if err != nil {
		return api.Change{}, errorf(api.CodeInvalid, "", "%v", err)
	}
	if _, ok := r.Node(req.Name); !ok {
		return api.Change{}, errorf(api.CodeNotFound, "node names: linker node list", "no node %q", req.Name)
	}
	p := s.prof.Clone()
	if nick == "" || nick == req.Name {
		delete(p.Nicknames, req.Name)
	} else {
		if p.Nicknames == nil {
			p.Nicknames = map[string]string{}
		}
		p.Nicknames[req.Name] = nick
	}
	summary := fmt.Sprintf("%q is shown as %q", req.Name, nick)
	if nick == "" || nick == req.Name {
		summary = fmt.Sprintf("%q is shown by its name", req.Name)
	}
	ch := api.Change{DryRun: req.DryRun, Revision: s.rev, Summary: summary}
	if req.DryRun {
		return ch, nil
	}
	if err := p.Save(s.profilePath()); err != nil {
		return api.Change{}, errorf(api.CodeInternal, "", "save profile: %v", err)
	}
	s.prof, s.rev = p, revision(p)
	ch.Revision, ch.Applied = s.rev, true
	return ch, nil
}
