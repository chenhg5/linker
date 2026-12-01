package daemon

import (
	"net/url"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

// histCore reports open connections and closed ones by cursor, like a
// real core; a restart (epoch++) answers an old cursor with everything.
type histCore struct {
	fakeCore
	open   []core.Connection
	closed []core.Connection
	epoch  uint64
}

func (h *histCore) Totals() (int64, int64, error)           { return 0, 0, nil }
func (h *histCore) Connections() ([]core.Connection, error) { return h.open, nil }
func (h *histCore) CloseConnection(string) error            { return nil }
func (h *histCore) ClosedConnections(since uint64) ([]core.Connection, uint64, error) {
	after := uint64(0)
	if since>>32 == h.epoch {
		after = since & 0xffffffff
	}
	var out []core.Connection
	for i, c := range h.closed {
		if uint64(i+1) > after {
			out = append(out, c)
		}
	}
	return out, h.epoch<<32 | uint64(len(h.closed)), nil
}

func newHistService(t *testing.T) (*Service, *histCore) {
	t.Helper()
	on := true
	h := &histCore{fakeCore: fakeCore{on: &on}, epoch: 1}
	s, err := New(Config{Home: t.TempDir(), Core: h, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	return s, h
}

func reqs(t *testing.T, s *Service, query string) api.RequestList {
	t.Helper()
	v, _ := url.ParseQuery(query)
	l, err := s.Requests(v)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRequestsHistory(t *testing.T) {
	s, h := newHistService(t)
	t0 := time.Unix(1000, 0)
	chrome := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	h.closed = []core.Connection{
		{ID: "a", Host: "openai.com", Process: chrome, Chain: []string{"Proxy", "jp-1"}, Start: t0, End: t0.Add(time.Second)},
		{ID: "b", Host: "baidu.com", Process: "/usr/bin/curl", Chain: []string{"DIRECT"}, Start: t0.Add(time.Second)},
	}
	h.open = []core.Connection{{ID: "c", Host: "github.com", Process: chrome, Chain: []string{"Proxy", "us-1"}, Start: t0.Add(2 * time.Second)}}

	l := reqs(t, s, "")
	if l.Total != 3 || l.Requests[0].ID != "c" || !l.Requests[0].Active || l.Requests[2].ID != "a" {
		t.Fatalf("all = %+v", l)
	}
	if r := l.Requests[2]; r.App != "Google Chrome" || r.Via != api.ViaProxy || r.Active {
		t.Fatalf("closed request = %+v", r)
	}
	if l := reqs(t, s, "via=direct"); l.Total != 1 || l.Requests[0].Host != "baidu.com" {
		t.Fatalf("via=direct = %+v", l)
	}
	if l := reqs(t, s, "app=chrome&state=closed"); l.Total != 1 || l.Requests[0].ID != "a" {
		t.Fatalf("app+state = %+v", l)
	}
	if l := reqs(t, s, "q=us-1"); l.Total != 1 || l.Requests[0].ID != "c" {
		t.Fatalf("q = %+v", l)
	}
	if l := reqs(t, s, "limit=1"); l.Total != 3 || len(l.Requests) != 1 {
		t.Fatalf("limit = %+v", l)
	}

	// c closes; the core restarts (new epoch) and still remembers a, b, c:
	// the history keeps one record each, and c is no longer active.
	h.open = nil
	h.closed = append(h.closed, core.Connection{ID: "c", Host: "github.com", Chain: []string{"Proxy", "us-1"}, Start: t0.Add(2 * time.Second), Download: 9})
	h.epoch = 2
	l = reqs(t, s, "")
	if l.Total != 3 || l.Requests[0].Active || l.Requests[0].Download != 9 {
		t.Fatalf("after restart = %+v", l)
	}

	for _, bad := range []string{"via=tunnel", "state=gone", "limit=x"} {
		v, _ := url.ParseQuery(bad)
		if _, err := s.Requests(v); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestRequestLogLimit(t *testing.T) {
	var l requestLog
	for i := range requestLimit + 10 {
		l.add([]core.Connection{{ID: string(rune('A'+i%26)) + time.Duration(i).String()}})
	}
	if got := len(l.closed()); got != requestLimit {
		t.Fatalf("kept %d", got)
	}
	if len(l.seen) != requestLimit {
		t.Fatalf("seen has %d", len(l.seen))
	}
}
