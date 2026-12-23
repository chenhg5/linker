package daemon

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/backup"
	"github.com/chenhg5/linker/internal/profile"
)

// uaServer serves one line and records the User-Agent of each request.
type uaServer struct {
	*httptest.Server
	mu  sync.Mutex
	got []string
}

func newUAServer(t *testing.T) *uaServer {
	u := &uaServer{}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.got = append(u.got, r.UserAgent())
		u.mu.Unlock()
		w.Write([]byte("socks5://127.0.0.1:12345#ua-node"))
	}))
	t.Cleanup(u.Close)
	return u
}

// last is the User-Agent of the last request.
func (u *uaServer) last(t *testing.T) string {
	t.Helper()
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.got) == 0 {
		t.Fatal("no request")
	}
	return u.got[len(u.got)-1]
}

// A subscription's own User-Agent is sent when it is added and updated;
// clearing it goes back to Linker's; one that cannot be sent is refused.
func TestSubscriptionUserAgent(t *testing.T) {
	srv := newUAServer(t)
	s, _ := newHistService(t)
	ctx := context.Background()
	req := subReq("air", srv.URL+"/sub", true)
	req.UserAgent = " clash-verge/v2.6.0 "
	if _, err := s.AddSubscription(ctx, req); err != nil {
		t.Fatal(err)
	}
	if got := srv.last(t); got != "clash-verge/v2.6.0" {
		t.Fatalf("add sent %q", got)
	}
	if info := s.Subscriptions(false)[0]; info.UserAgent != "clash-verge/v2.6.0" {
		t.Fatalf("listed %q", info.UserAgent)
	}
	if _, err := s.UpdateSubscriptions(ctx, []string{"air"}); err != nil {
		t.Fatal(err)
	}
	if got := srv.last(t); got != "clash-verge/v2.6.0" {
		t.Fatalf("update sent %q", got)
	}
	other := "mihomo/1.19"
	if _, err := s.SetSubscription(api.SubscriptionSet{Name: "air", UserAgent: &other}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateSubscriptions(ctx, []string{"air"}); err != nil {
		t.Fatal(err)
	}
	if got := srv.last(t); got != other {
		t.Fatalf("after set, update sent %q", got)
	}
	empty := ""
	if _, err := s.SetSubscription(api.SubscriptionSet{Name: "air", UserAgent: &empty}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateSubscriptions(ctx, []string{"air"}); err != nil {
		t.Fatal(err)
	}
	if got := srv.last(t); got != subscriptionUA || !strings.HasPrefix(got, "Linker/") {
		t.Fatalf("cleared, update sent %q", got)
	}

	var ae *api.Error
	bad := "a\r\nX-Injected: 1"
	if _, err := s.SetSubscription(api.SubscriptionSet{Name: "air", UserAgent: &bad}); !errors.As(err, &ae) || ae.Code != api.CodeBadRequest {
		t.Fatalf("set with a line break: %v", err)
	}
	long := strings.Repeat("x", profile.MaxUserAgent+1)
	req = subReq("long", srv.URL+"/long", false)
	req.UserAgent = long
	if _, err := s.AddSubscription(ctx, req); !errors.As(err, &ae) || ae.Code != api.CodeBadRequest {
		t.Fatalf("add with a long one: %v", err)
	}
}

// Checking a backup before restoring it downloads its subscriptions with
// their own User-Agent.
func TestRestorePreviewSendsSubscriptionUserAgent(t *testing.T) {
	srv := newUAServer(t)
	s, _ := newBackupService(t)
	p := s.prof.Clone()
	p.Subscriptions = []profile.Subscription{{Name: "Fixture", URL: srv.URL, UserAgent: "clash-verge/v2.6.0"}}
	p.Groups = []profile.Group{{Name: "Proxy", Type: "select", Use: []string{"Fixture"}}}
	p.Rules = []string{"MATCH,Proxy"}
	doc, _ := backup.Export(p, nil, nil, true)
	b, _ := backup.Encode(doc)
	if v := restorePreviewOf(t, s, string(b)); !v.CanApply {
		t.Fatal(v.Issues)
	}
	if got := srv.last(t); got != "clash-verge/v2.6.0" {
		t.Fatalf("preview sent %q", got)
	}
}

// A Clash import: global-ua and a provider's header User-Agent reach the
// subscriptions and are sent on the next update; a subscription the
// profile has with the same URL takes it when it has none.
func TestClashImportUserAgent(t *testing.T) {
	srv := newUAServer(t)
	s, _ := newHistService(t)
	ctx := context.Background()
	if _, err := s.AddSubscription(ctx, subReq("mine", srv.URL+"/kept", false)); err != nil {
		t.Fatal(err)
	}
	yaml := `
global-ua: clash-verge/v2.6.0
proxy-providers:
  kept: {type: http, url: "` + srv.URL + `/kept"}
  own: {type: http, url: "` + srv.URL + `/own", header: {User-Agent: [mihomo/1.19]}}
proxy-groups:
  - {name: Proxy, type: select, use: [kept, own]}
rules:
  - MATCH,Proxy
`
	res, err := s.ImportClash(api.ClashImport{YAML: yaml})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Dropped {
		if strings.Contains(d.Item+d.Reason, "global-ua") || strings.Contains(d.Reason, "header") {
			t.Fatalf("reported as not imported: %+v", d)
		}
	}
	ua := map[string]string{}
	for _, sub := range s.Subscriptions(false) {
		ua[sub.Name] = sub.UserAgent
	}
	if ua["mine"] != "clash-verge/v2.6.0" || ua["own"] != "mihomo/1.19" || len(ua) != 2 {
		t.Fatalf("user agents: %v", ua)
	}
	srv.mu.Lock()
	srv.got = nil
	srv.mu.Unlock()
	if _, err := s.UpdateSubscriptions(ctx, nil); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	got := slices.Sorted(slices.Values(srv.got))
	srv.mu.Unlock()
	if !slices.Equal(got, []string{"clash-verge/v2.6.0", "mihomo/1.19"}) {
		t.Fatalf("updates sent %q", got)
	}
}

// A Clash Verge Rev Merge file's global-ua: the subscriptions in its scope
// without their own take it; a file with nothing else still imports.
func TestImportCVRGlobalUA(t *testing.T) {
	srv := newUAServer(t)
	s, _ := newHistService(t)
	ctx := context.Background()
	for _, n := range []string{"a", "b"} {
		if _, err := s.AddSubscription(ctx, subReq(n, srv.URL+"/"+n, false)); err != nil {
			t.Fatal(err)
		}
	}
	own := "mihomo/1.19"
	if _, err := s.SetSubscription(api.SubscriptionSet{Name: "b", UserAgent: &own}); err != nil {
		t.Fatal(err)
	}
	merge := "global-ua: clash-verge/v2.6.0\n"
	pre, err := s.ImportCVR(api.OverrideImportCVR{YAML: merge, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pre.UserAgentSet, []string{"a"}) || s.prof.Subscriptions[0].UserAgent != "" {
		t.Fatalf("dry run: %v, saved %q", pre.UserAgentSet, s.prof.Subscriptions[0].UserAgent)
	}
	if _, err := s.ImportCVR(api.OverrideImportCVR{YAML: merge}); err != nil {
		t.Fatal(err)
	}
	ua := map[string]string{}
	for _, sub := range s.Subscriptions(false) {
		ua[sub.Name] = sub.UserAgent
	}
	if ua["a"] != "clash-verge/v2.6.0" || ua["b"] != own {
		t.Fatalf("user agents: %v", ua)
	}
	// Scoped to b, which has its own: nothing to import.
	if _, err := s.ImportCVR(api.OverrideImportCVR{YAML: merge, Name: "b-ua", Scope: profile.OverrideScopeSubscription + "b"}); err == nil {
		t.Fatal("a global-ua no subscription takes was imported")
	}
}
