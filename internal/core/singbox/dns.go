package singbox

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/miekg/dns"

	"github.com/chenhg5/linker/internal/core"
)

var _ core.DNSResolver = (*Core)(nil)

// QueryDNS implements core.DNSResolver through the core's stats API,
// which runs the query through the DNS rules.
func (c *Core) QueryDNS(ctx context.Context, name, qtype string) (*core.DNSResponse, error) {
	k, err := c.ctl()
	if err != nil {
		return nil, err
	}
	var resp struct {
		Status int `json:"Status"`
		Answer []struct {
			Name string `json:"name"`
			Type uint16 `json:"type"`
			TTL  uint32 `json:"TTL"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	q := url.Values{"name": {name}, "type": {strings.ToUpper(qtype)}}
	if err := k.doCtx(ctx, http.MethodGet, "/dns/query?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	out := &core.DNSResponse{Rcode: dns.RcodeToString[resp.Status]}
	for _, a := range resp.Answer {
		out.Answers = append(out.Answers, core.DNSRecord{
			Name: strings.TrimSuffix(a.Name, "."), Type: dns.TypeToString[a.Type], TTL: a.TTL,
			Data: strings.TrimSpace(a.Data),
		})
	}
	return out, nil
}
