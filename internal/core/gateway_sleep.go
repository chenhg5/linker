package core

import (
	"context"
	"github.com/chenhg5/linker/internal/power"
)

// GatewayLidKeeper is optional: older Helpers and non-macOS cores keep
// working without this capability. A lease is tied to its live connection.
type GatewayLidKeeper interface {
	KeepGatewayLid(context.Context) (GatewayLidLease, error)
}
type GatewayLidLease interface {
	power.Lease
	State() power.LidState
}
