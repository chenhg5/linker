package singbox

import (
	"net"
	"net/netip"
	"testing"

	"github.com/gofrs/uuid/v5"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	C "github.com/sagernet/sing-box/constant"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/core"
)

func TestTailnetNotesUseOutboundType(t *testing.T) {
	for _, tc := range []struct{ typ, tag, want string }{
		{compile.TypeTailscaleDirect, "tailscale-direct-2", "DIRECT"},
		{C.TypeTrojan, compile.TagTailscaleDirect, compile.TagTailscaleDirect},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			// Embedding the adapter supplies identity without dialing any network.
			ob := &tailscaleDirect{outbound.NewAdapter(tc.typ, tc.tag, nil, nil)}
			md := adapter.InboundContext{OutboundChain: []adapter.Outbound{ob}}
			notes := newConnNotes()
			id := uuid.Must(uuid.NewV4())
			for i := 0; i <= notesLimit; i++ {
				notes.update(uuid.Must(uuid.NewV4()), func(v *connNote) { v.reason = "fixture" })
			}
			original := []string{tc.tag, "Group"} // tracker order is reversed
			c := trackerConnection(&trafficcontrol.TrackerMetadata{
				ID: id, Metadata: md, OutboundType: tc.typ, Chain: original,
			}, false)
			notes.apply(&c, id)
			if c.Chain[1] != tc.want || original[0] != tc.tag {
				t.Fatalf("chain %v, original %v", c.Chain, original)
			}
			if isDirect(md) != (tc.typ == compile.TypeTailscaleDirect) {
				t.Fatal("direct detection trusted the tag")
			}
		})
	}
}

type selectedUDPFixture struct {
	net.PacketConn
	ip netip.Addr
}

func (c selectedUDPFixture) DestinationAddr() netip.Addr { return c.ip }

func TestUDPNotesUseSuccessfulSelectedAddress(t *testing.T) {
	notes := newConnNotes()
	id := uuid.Must(uuid.NewV4())
	conn := &notePacketConn{notes: notes, id: id, direct: true}
	// The successful socket selects the second DNS candidate. No initial
	// candidate is recorded as if it had already been reached.
	if err := conn.PacketConnHandshakeSuccess(selectedUDPFixture{ip: netip.MustParseAddr("100.80.0.2")}); err != nil {
		t.Fatal(err)
	}
	c := core.Connection{}
	notes.apply(&c, id)
	if c.DestIP != "100.80.0.2" {
		t.Fatalf("selected UDP destination = %q", c.DestIP)
	}
}
