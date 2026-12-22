package daemon

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/chenhg5/linker/internal/api"
)

// Everyday events have codes, so apps can say them in the person's
// language; the coded list leaves the rest out and never notifies.
func TestCodedEvents(t *testing.T) {
	var down atomic.Bool
	lines := ""
	for _, n := range []string{"a-1", "a-2"} {
		lines += "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:fixture")) + "@127.0.0.1:9#" + n + "\n"
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(lines))
	}))
	defer srv.Close()
	s, _ := newHistService(t)
	ctx := context.Background()
	var add api.SubscriptionAdd
	add.Name, add.URL, add.Group, add.Update = "air", srv.URL, "Proxy", true
	if _, err := s.AddSubscription(ctx, add); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	last := func(code string) api.Event {
		t.Helper()
		evs := s.CodedEvents(0).Events
		for i := len(evs) - 1; i >= 0; i-- {
			if evs[i].Code == code {
				return evs[i]
			}
		}
		t.Fatalf("no %s in %+v", code, evs)
		return api.Event{}
	}
	last(api.EvCoreStarted)
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "a-2"}); err != nil {
		t.Fatal(err)
	}
	if e := last(api.EvGroupChosen); e.Args["group"] != "Proxy" || e.Args["to"] != "a-2" {
		t.Fatalf("chosen: %+v", e)
	}
	if _, err := s.UpdateSubscriptions(ctx, []string{"air"}); err != nil {
		t.Fatal(err)
	}
	if e := last(api.EvSubRefreshed); e.Args["names"] != "air" || e.Args["lines"] != "2" || e.Text != "air updated: 2 line(s)" {
		t.Fatalf("refreshed: %+v", e)
	}
	if e := last(api.EvCoreReloaded); e.Args["change"] != api.SumSubsUpdated {
		t.Fatalf("reloaded: %+v", e)
	}
	down.Store(true)
	_, _ = s.UpdateSubscriptions(ctx, []string{"air"})
	if e := last(api.EvSubFailed); e.Args["name"] != "air" {
		t.Fatalf("failed: %+v", e)
	}
	if n := s.Notifications(0).Recent; len(n) != 0 {
		t.Fatalf("everyday events notified: %+v", n)
	}

	s.event("speed", "only in the log")
	if evs := s.CodedEvents(1).Events; len(evs) != 1 || evs[0].Code != api.EvSubFailed {
		t.Fatalf("the latest coded event: %+v", evs)
	}
	if evs := s.Events(1).Events; evs[0].Text != "only in the log" {
		t.Fatalf("the whole log: %+v", evs)
	}
}
