package singbox

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func tailnetSocketControl(ctx context.Context, target netip.Addr, raw syscall.RawConn) error {
	iface, err := findTailscaleDNSInterface(ctx)
	if err != nil {
		return err
	}
	family := "-inet"
	if target.Is6() {
		family = "-inet6"
	}
	b, err := tailscaleObservation(ctx, "/sbin/route", "-n", "get", family, target.String())
	if err != nil {
		return err
	}
	var route string
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok && k == "interface" {
			route = strings.TrimSpace(v)
		}
	}
	if route != iface.Name {
		return errors.New("tailnet destination route differs from the verified Tailscale interface")
	}
	var bindErr error
	if err := raw.Control(func(fd uintptr) {
		if target.Is6() {
			bindErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_BOUND_IF, iface.Index)
		} else {
			bindErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, iface.Index)
		}
	}); err != nil {
		return err
	}
	return bindErr
}

func dialTailnet(ctx context.Context, network string, target netip.AddrPort) (net.Conn, error) {
	d := net.Dialer{ControlContext: func(ctx context.Context, _, _ string, raw syscall.RawConn) error {
		return tailnetSocketControl(ctx, target.Addr(), raw)
	}}
	family := "4"
	if target.Addr().Is6() {
		family = "6"
	}
	return d.DialContext(ctx, network+family, target.String())
}

func listenTailnet(ctx context.Context, target netip.Addr) (net.PacketConn, error) {
	l := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		return tailnetSocketControl(ctx, target, raw)
	}}
	network, address := "udp4", "0.0.0.0:0"
	if target.Is6() {
		network, address = "udp6", "[::]:0"
	}
	return l.ListenPacket(ctx, network, address)
}
