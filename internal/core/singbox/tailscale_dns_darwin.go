package singbox

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/chenhg5/linker/internal/netaudit"
)

func tailscaleObservation(ctx context.Context, path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, path, args...).Output()
	if err != nil {
		return nil, errors.New("Tailscale interface observation unavailable")
	}
	return b, nil
}

func findTailscaleDNSInterface(ctx context.Context) (*net.Interface, error) {
	b, err := tailscaleObservation(ctx, "/sbin/route", "-n", "get", "-inet", "100.100.100.100")
	if err != nil {
		return nil, err
	}
	var name string
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok && k == "interface" {
			name = strings.TrimSpace(v)
		}
	}
	if name == "" {
		return nil, errors.New("no route to Tailscale DNS")
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, errors.New("Tailscale route interface disappeared")
	}
	addresses, err := iface.Addrs()
	if err != nil {
		return nil, errors.New("Tailscale interface addresses unavailable")
	}
	var prefixes []netip.Prefix
	for _, address := range addresses {
		if p, err := netip.ParsePrefix(address.String()); err == nil {
			prefixes = append(prefixes, p)
		}
	}
	b, err = tailscaleObservation(ctx, "/usr/sbin/scutil", "--dns")
	if err != nil {
		return nil, err
	}
	if err := validateTailscaleDNSInterface(name, *iface, prefixes, netaudit.ParseResolvers(string(b))); err != nil {
		return nil, err
	}
	return iface, nil
}

func dialTailscaleDNS(ctx context.Context, network, address string) (net.Conn, error) {
	return dialTailscaleDNSWith(ctx, network, address, findTailscaleDNSInterface)
}

func dialTailscaleDNSWith(ctx context.Context, network, address string, discover func(context.Context) (*net.Interface, error)) (net.Conn, error) {
	d := net.Dialer{ControlContext: func(ctx context.Context, _ string, _ string, raw syscall.RawConn) error {
		// Discovery happens inside socket creation, immediately before binding.
		iface, err := discover(ctx)
		if err != nil {
			return err
		}
		var bindErr error
		if err := raw.Control(func(fd uintptr) {
			bindErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, iface.Index)
		}); err != nil {
			return err
		}
		return bindErr
	}}
	return d.DialContext(ctx, network+"4", address)
}
