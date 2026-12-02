package singbox

import (
	"context"
	"errors"
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

func TestTailscaleDNSNativeSocketBinding(t *testing.T) {
	iface, err := net.InterfaceByName("lo0")
	if err != nil {
		t.Fatal(err)
	}
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	conn, err := dialTailscaleDNSWith(context.Background(), "udp", pc.LocalAddr().String(),
		func(context.Context) (*net.Interface, error) { return iface, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	raw, err := conn.(*net.UDPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var index int
	var socketErr error
	err = raw.Control(func(fd uintptr) {
		index, socketErr = unix.GetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF)
	})
	if err != nil || socketErr != nil || index != iface.Index {
		t.Fatalf("socket interface = %d, want %d; %v, %v", index, iface.Index, err, socketErr)
	}
}

func TestTailscaleDNSNativeDiscoveryFailure(t *testing.T) {
	want := errors.New("route is a physical interface")
	conn, err := dialTailscaleDNSWith(context.Background(), "udp", "127.0.0.1:53",
		func(context.Context) (*net.Interface, error) { return nil, want })
	if conn != nil || !errors.Is(err, want) {
		t.Fatalf("discovery rejection did not prevent a usable socket: %v, %v", conn, err)
	}
}
