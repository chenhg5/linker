package remote

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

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
