// Package testutil holds helpers shared by tests. It is imported only from
// _test.go files.
package testutil

import (
	"math/rand/v2"
	"net"
	"strconv"
	"testing"
)

// FreePort returns a port on 127.0.0.1 that is free for both TCP and UDP
// (Shadowsocks and mixed inbounds listen on both). Windows reserves ranges
// of ports (Hyper-V, WSL), often inside the dynamic range the system hands
// out, so a port it gives for one protocol may be refused for the other.
// It tries ports the system gives for UDP, then for TCP, then random ports
// below the dynamic range; each must take both.
func FreePort(t testing.TB) int {
	t.Helper()
	var last error
	for i := 0; i < 300; i++ {
		var port int
		switch {
		case i < 200 && i%2 == 0:
			u, err := net.ListenPacket("udp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port = u.LocalAddr().(*net.UDPAddr).Port
			u.Close()
		case i < 200:
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port = l.Addr().(*net.TCPAddr).Port
			l.Close()
		default:
			port = 20000 + rand.IntN(20000)
		}
		if last = bothFree(port); last == nil {
			return port
		}
	}
	t.Fatalf("no port free for both TCP and UDP: %v", last)
	return 0
}

// bothFree reports whether port can be listened on over TCP and UDP.
func bothFree(port int) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer l.Close()
	u, err := net.ListenPacket("udp", addr)
	if err != nil {
		return err
	}
	return u.Close()
}
