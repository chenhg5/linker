package dual

import (
	"context"
	"github.com/chenhg5/linker/internal/core"
)

func (d *Core) KeepGatewayLid(ctx context.Context) (core.GatewayLidLease, error) {
	if k, ok := d.cur().(core.GatewayLidKeeper); ok {
		return k.KeepGatewayLid(ctx)
	}
	return nil, core.ErrHelperTooOld
}

var _ core.GatewayLidKeeper = (*Core)(nil)
