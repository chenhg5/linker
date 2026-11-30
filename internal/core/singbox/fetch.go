package singbox

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/chenhg5/linker/internal/core"
)

var _ core.Fetcher = (*Core)(nil)

// Fetch implements core.Fetcher: a GET through the named outbound, the
// body capped at 64 KB.
func (c *Core) Fetch(ctx context.Context, outbound, url string) ([]byte, error) {
	b, err := c.running()
	if err != nil {
		return nil, err
	}
	ob, ok := b.Outbound().Outbound(outbound)
	if !ok {
		return nil, fmt.Errorf("outbound %q not found", outbound)
	}
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return ob.DialContext(ctx, network, M.ParseSocksaddr(addr))
		},
		DisableKeepAlives: true,
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Linker")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}
