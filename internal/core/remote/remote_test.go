package remote

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

func TestLifecycleVersionCheckHonorsDeadline(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	c := &Client{hc: &http.Client{Transport: transport}}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.LinkerVersionContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lifecycle check ignored deadline: %v", err)
	}
}

type histCore struct{ core.Core }

func (histCore) ClosedConnections(since uint64) ([]core.Connection, uint64, error) {
	all := []core.Connection{{ID: "1", Host: "a.com", SourceIP: "192.0.2.2", SourcePort: "50000", SourceName: "TV.local"}, {ID: "2", Host: "b.com", End: time.Unix(5, 0)}}
	if since >= 2 {
		return nil, 2, nil
	}
	return all[since:], 2, nil
}

func serve(t *testing.T, h http.Handler) *Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "lr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets: %v", err)
	}
	srv := &http.Server{Handler: h}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return Dial(sock)
}

func TestClosedConnections(t *testing.T) {
	c := serve(t, Handler(histCore{}))
	conns, next, err := c.ClosedConnections(0)
	if err != nil || next != 2 || len(conns) != 2 || conns[1].Host != "b.com" || !conns[1].End.Equal(time.Unix(5, 0)) {
		t.Fatalf("got %+v, %d, %v", conns, next, err)
	}
	if conns[0].SourceIP != "192.0.2.2" || conns[0].SourcePort != "50000" || conns[0].SourceName != "TV.local" {
		t.Fatalf("source metadata lost: %+v", conns[0])
	}
	conns, next, err = c.ClosedConnections(next)
	if err != nil || next != 2 || len(conns) != 0 {
		t.Fatalf("second read: %+v, %d, %v", conns, next, err)
	}
}

func TestClosedConnectionsOldHelper(t *testing.T) {
	// A helper from before /closed existed answers 404: no history, no error.
	mux := http.NewServeMux()
	mux.HandleFunc("POST /info", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) })
	c := serve(t, mux)
	conns, next, err := c.ClosedConnections(7)
	if err != nil || len(conns) != 0 || next != 7 {
		t.Fatalf("got %+v, %d, %v", conns, next, err)
	}
}

// logCore hands lines to its sink when told to.
type logCore struct {
	histCore
	sink *func(core.LogLine)
}

func (c logCore) SetLogSink(fn func(core.LogLine)) { *c.sink = fn }

// The helper serves its core's log lines after a cursor.
func TestLogs(t *testing.T) {
	var sink func(core.LogLine)
	c := serve(t, Handler(logCore{sink: &sink}))
	if sink == nil {
		t.Fatal("Handler did not take the core's log")
	}
	sink(core.LogLine{Level: "info", Text: "one"})
	sink(core.LogLine{Level: "warn", Text: "two"})
	lines, next, err := c.Logs(context.Background(), 0)
	if err != nil || next != 2 || len(lines) != 2 || lines[1].Text != "two" || lines[1].ID != 2 {
		t.Fatalf("%+v %d %v", lines, next, err)
	}
	sink(core.LogLine{Level: "info", Text: "three"})
	if lines, next, err = c.Logs(context.Background(), next); err != nil || next != 3 || len(lines) != 1 || lines[0].Text != "three" {
		t.Fatalf("after: %+v %d %v", lines, next, err)
	}
}

func TestLogRingRestart(t *testing.T) {
	r := core.NewLogRing(3)
	for _, s := range []string{"a", "b", "c", "d"} {
		r.Add(core.LogLine{Text: s})
	}
	lines, next := r.Since(0)
	if len(lines) != 3 || lines[0].Text != "b" || next != 4 {
		t.Fatalf("%+v %d", lines, next)
	}
	// A cursor from before a restart (beyond the ring) reads everything.
	if lines, _ := r.Since(99); len(lines) != 3 {
		t.Fatalf("restart: %+v", lines)
	}
}
