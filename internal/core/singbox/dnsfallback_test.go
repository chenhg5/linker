package singbox

import (
	"context"
	"errors"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	boxdns "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
)

// fakeDNS answers with addr after wait, or never (hang), or fails.
type fakeDNS struct {
	boxdns.TransportAdapter
	addr  string
	wait  time.Duration
	hang  atomic.Bool
	fail  atomic.Bool
	calls atomic.Int32
}

func newFakeDNS(tag, addr string, wait time.Duration) *fakeDNS {
	return &fakeDNS{TransportAdapter: boxdns.NewTransportAdapter("fake", tag, nil), addr: addr, wait: wait}
}

func (f *fakeDNS) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (f *fakeDNS) Close() error                                   { return nil }
func (f *fakeDNS) Reset()                                         {}
func (f *fakeDNS) ExchangeAsync(ctx context.Context, q *dns.Msg, cb func(*dns.Msg, error)) {
	go func() { cb(f.Exchange(ctx, q)) }()
}
func (f *fakeDNS) Exchange(ctx context.Context, q *dns.Msg) (*dns.Msg, error) {
	f.calls.Add(1)
	if f.hang.Load() {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.fail.Load() {
		return nil, errors.New("refused")
	}
	select {
	case <-time.After(f.wait):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	r := new(dns.Msg)
	r.SetReply(q)
	a := netip.MustParseAddr(f.addr)
	r.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: a.AsSlice()}}
	return r, nil
}

func fallbackFor(t *testing.T, servers ...adapter.DNSTransport) *dnsFallback {
	t.Helper()
	tags := make([]string, len(servers))
	for i, s := range servers {
		tags[i] = s.Tag()
	}
	tr, err := newDNSFallback(context.Background(), log.NewNOPFactory().Logger(), core.TagDNSDirect, dnsFallbackOptions{Servers: tags})
	if err != nil {
		t.Fatal(err)
	}
	f := tr.(*dnsFallback)
	f.servers = servers
	return f
}

func lookup(t *testing.T, f *dnsFallback) (string, time.Duration) {
	t.Helper()
	q := new(dns.Msg)
	q.SetQuestion("fanyi.baidu.com.", dns.TypeA)
	start := time.Now()
	r, err := f.Exchange(context.Background(), q)
	took := time.Since(start)
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	return r.Answer[0].(*dns.A).A.String(), took
}

// The network's DNS server (from DHCP) has stopped answering (#290): each
// lookup is answered by a fallback server after the delay, not after a
// DNS timeout; after a few, it is "failing"; once it answers, it is not.
func TestDNSFallbackDeadFirstServer(t *testing.T) {
	dhcp := newFakeDNS("dhcp", "10.0.0.1", 5*time.Millisecond)
	dhcp.hang.Store(true)
	ali := newFakeDNS("ali", "10.0.0.2", 10*time.Millisecond)
	cf := newFakeDNS("cf", "10.0.0.3", 200*time.Millisecond)
	f := fallbackFor(t, dhcp, ali, cf)

	for i := 0; i < dnsFallbackFailing; i++ {
		addr, took := lookup(t, f)
		if addr != "10.0.0.2" {
			t.Fatalf("lookup %d answered by %s, want the fastest fallback", i, addr)
		}
		if took < dnsFallbackDelay || took > dnsFallbackDelay+300*time.Millisecond {
			t.Fatalf("lookup %d took %v, want about the delay (%v)", i, took, dnsFallbackDelay)
		}
	}
	h := f.health()
	if !h.Fallback || !h.Failing || h.Since.IsZero() || h.FallbackAnswers != int64(dnsFallbackFailing) {
		t.Fatalf("health after %d misses: %+v", dnsFallbackFailing, h)
	}

	// The router's DNS server is back: answered by it, at once.
	dhcp.hang.Store(false)
	addr, took := lookup(t, f)
	if addr != "10.0.0.1" || took > 100*time.Millisecond {
		t.Fatalf("first server back: %s in %v", addr, took)
	}
	if h := f.health(); h.Failing {
		t.Fatalf("still failing after it answered: %+v", h)
	}
}

// A first server that fails at once (refused) does not wait for the delay.
func TestDNSFallbackFirstServerErrors(t *testing.T) {
	dhcp := newFakeDNS("dhcp", "10.0.0.1", 0)
	dhcp.fail.Store(true)
	ali := newFakeDNS("ali", "10.0.0.2", 5*time.Millisecond)
	f := fallbackFor(t, dhcp, ali)
	addr, took := lookup(t, f)
	if addr != "10.0.0.2" || took > 150*time.Millisecond {
		t.Fatalf("after a refusal: %s in %v", addr, took)
	}
}

// A healthy first server: the others are never asked.
func TestDNSFallbackHealthyFirstServer(t *testing.T) {
	dhcp := newFakeDNS("dhcp", "10.0.0.1", 5*time.Millisecond)
	ali := newFakeDNS("ali", "10.0.0.2", 5*time.Millisecond)
	f := fallbackFor(t, dhcp, ali)
	for range 5 {
		if addr, _ := lookup(t, f); addr != "10.0.0.1" {
			t.Fatalf("answered by %s", addr)
		}
	}
	if ali.calls.Load() != 0 {
		t.Fatalf("the fallback was asked %d times", ali.calls.Load())
	}
	if h := f.health(); h.Failing || h.FallbackAnswers != 0 {
		t.Fatalf("health: %+v", h)
	}
}

// Every server fails: the error, not a hang.
func TestDNSFallbackAllFail(t *testing.T) {
	a := newFakeDNS("a", "10.0.0.1", 0)
	b := newFakeDNS("b", "10.0.0.2", 0)
	a.fail.Store(true)
	b.fail.Store(true)
	f := fallbackFor(t, a, b)
	q := new(dns.Msg)
	q.SetQuestion("x.example.", dns.TypeA)
	if _, err := f.Exchange(context.Background(), q); err == nil {
		t.Fatal("no error when every server failed")
	}
}
