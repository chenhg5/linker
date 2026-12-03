package profile

import "fmt"

// Enhanced-mode stacks (TUNStack).
const (
	TUNStackSystem = "system"
	TUNStackGVisor = "gvisor"
	TUNStackMixed  = "mixed"
)

// TUNStacks are the allowed TUNStack values.
var TUNStacks = []string{TUNStackSystem, TUNStackGVisor, TUNStackMixed}

// TUN MTU limits: IPv6's minimum to sing-box's default.
const (
	MinTUNMTU = 1280
	MaxTUNMTU = 9000
)

// NetworkError is an advanced network setting out of bounds: Field is its
// profile key and Args its values (the daemon names the reason code).
type NetworkError struct {
	Field string
	Args  map[string]string
	msg   string
}

func (e *NetworkError) Error() string { return e.msg }

// CheckNetwork checks the advanced network settings.
func (p *Profile) CheckNetwork() *NetworkError {
	if p.TUNStack != "" {
		ok := false
		for _, s := range TUNStacks {
			ok = ok || s == p.TUNStack
		}
		if !ok {
			return &NetworkError{Field: "tun_stack", Args: map[string]string{"value": p.TUNStack},
				msg: fmt.Sprintf("tun_stack %q: want system, gvisor or mixed", p.TUNStack)}
		}
	}
	if p.TUNMTU != 0 && (p.TUNMTU < MinTUNMTU || p.TUNMTU > MaxTUNMTU) {
		return &NetworkError{Field: "tun_mtu",
			Args: map[string]string{"value": fmt.Sprint(p.TUNMTU), "min": fmt.Sprint(MinTUNMTU), "max": fmt.Sprint(MaxTUNMTU)},
			msg:  fmt.Sprintf("tun_mtu %d: want %d to %d", p.TUNMTU, MinTUNMTU, MaxTUNMTU)}
	}
	return nil
}

// IPv6Off: IPv6 is turned off (ipv6: false).
func (p *Profile) IPv6Off() bool { return p.IPv6 != nil && !*p.IPv6 }
