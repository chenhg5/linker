package singbox

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The table names this test as the owner of its own connection.
func TestTCPTableFindsOwnConnection(t *testing.T) {
	read, path := newTCPTable()
	if read == nil {
		t.Fatal("no table")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	local, remote := c.LocalAddr().(*net.TCPAddr).AddrPort(), c.RemoteAddr().(*net.TCPAddr).AddrPort()
	for range 2 { // the second read reuses the buffer
		var pid uint32
		if err := read(func(r tcpRow) {
			if r.local == local && r.remote == remote {
				pid = r.pid
			}
		}); err != nil {
			t.Fatal(err)
		}
		if pid != uint32(os.Getpid()) {
			t.Fatalf("owner %d, want %d", pid, os.Getpid())
		}
		self, _ := os.Executable()
		if p := path(pid); !strings.EqualFold(filepath.Base(p), filepath.Base(self)) {
			t.Fatalf("path %q, want %q", p, self)
		}
	}
}

// An app that connects and closes at once is still named while the other
// end has not closed (FIN_WAIT_2): Linker's end is open until the
// connection is routed, which is what lets appLookup queue lookups.
func TestTCPTableNamesClosedConnection(t *testing.T) {
	read, _ := newTCPTable()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	local, remote := c.LocalAddr().(*net.TCPAddr).AddrPort(), c.RemoteAddr().(*net.TCPAddr).AddrPort()
	c.Close()
	for _, after := range []time.Duration{0, 50 * time.Millisecond, 500 * time.Millisecond} {
		time.Sleep(after)
		var rows []tcpRow
		if err := read(func(r tcpRow) {
			if r.local == local && r.remote == remote {
				rows = append(rows, r)
			}
		}); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].pid != uint32(os.Getpid()) {
			t.Errorf("%v later: %+v, want this process (%d)", after, rows, os.Getpid())
		}
	}
}
