package daemon

import (
	"context"
	"errors"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/sysproxy"
)

// How long the Linker Helper may take: it runs a command or two for each
// network service and setting.
const (
	helperProxyTimeout = 30 * time.Second
	helperReadyTimeout = 2 * time.Second
)

// bypassingProxy is a SystemProxy that takes hosts to leave out, besides
// the built-in ones.
type bypassingProxy interface {
	EnableBypassing(host string, port int, extra []string) error
}

// setOSProxy points the OS proxy at Linker, or turns it off. Linker does
// it as the user; where macOS lets only an administrator (a standard
// account, or "Require an administrator password to access system-wide
// settings"), the Linker Helper does it when it can. Callers hold s.mu.
func (s *Service) setOSProxy(on bool) error {
	host, port, lerr := s.listenHostPort()
	var err error
	if on {
		if lerr != nil {
			return lerr
		}
		if o, ok := s.sys.(bypassingProxy); ok && len(s.prof.SystemProxyBypass) > 0 {
			err = o.EnableBypassing(host, port, s.prof.SystemProxyBypass)
		} else {
			err = s.sys.Enable(host, port)
		}
	} else {
		err = s.sys.Disable()
	}
	if !errors.Is(err, sysproxy.ErrAdminRequired) || lerr != nil {
		return err
	}
	if host == "localhost" {
		host = "127.0.0.1" // the Helper takes no names
	}
	h, ok := s.core.(core.SystemProxySetter)
	if !ok || !s.helperHas(core.FeatureSystemProxy) {
		return &proxyAdminError{err: err, outdated: ok && s.helperAnswers()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), helperProxyTimeout)
	defer cancel()
	var bypass []string
	if on && len(s.prof.SystemProxyBypass) > 0 {
		if s.helperHas(core.FeatureSystemProxyBypass) {
			bypass = s.prof.SystemProxyBypass
		} else {
			s.event("network", "the system proxy is on without your own bypass entries: the Linker Helper that sets it is older than Linker; update it in Settings")
		}
	}
	if herr := h.SetSystemProxy(ctx, on, host, port, bypass); herr != nil {
		return &proxyAdminError{err: errors.Join(err, herr)}
	}
	return nil
}

// helperAnswers: a Linker Helper runs, whatever it can do.
func (s *Service) helperAnswers() bool {
	h, ok := s.core.(interface{ HelperReady(context.Context) bool })
	if !ok {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), helperReadyTimeout)
	defer cancel()
	return h.HelperReady(ctx)
}

// proxyAdminError: macOS lets only an administrator change the system
// proxy, and the Linker Helper did not do it either. outdated: the Helper
// runs, but is too old to (it lacks core.FeatureSystemProxy).
type proxyAdminError struct {
	err      error
	outdated bool
}

func (e *proxyAdminError) Error() string {
	return "macOS lets only an administrator change the system proxy: " + e.err.Error()
}

func (e *proxyAdminError) Unwrap() error { return e.err }

func (e *proxyAdminError) code() string {
	if e.outdated {
		return api.ReasonSysProxyHelperOld
	}
	return api.ReasonSysProxyAdmin
}

// proxyReason is the reason code of a system proxy that could not be set,
// for a change that did the rest ("" for any other failure).
func proxyReason(err error) string {
	var admin *proxyAdminError
	if errors.As(err, &admin) {
		return admin.code()
	}
	return ""
}

func (e *proxyAdminError) api() error {
	if e.outdated {
		return reason(actFirst(errorf(api.CodeUnavailable, api.SystemProxySuggestions[api.ReasonSysProxyHelperOld], "%v", e)), api.ReasonSysProxyHelperOld)
	}
	return reason(actFirst(errorf(api.CodeUnavailable, api.SystemProxySuggestions[api.ReasonSysProxyAdmin], "%v", e)), api.ReasonSysProxyAdmin)
}
