package singbox

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
