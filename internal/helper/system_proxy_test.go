package helper

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
)

type proxySpy struct {
	set, cleared []string
	enableErr    error
}

func testSystemProxy(t *testing.T, spy *proxySpy) *systemProxy {
	return &systemProxy{
		dir: t.TempDir(),
		enable: func(h string, p int) error {
			spy.set = append(spy.set, netip.AddrPortFrom(netip.MustParseAddr(h), uint16(p)).String())
			return spy.enableErr
		},
		disableAt: func(s ...string) error { spy.cleared = append(spy.cleared, strings.Join(s, "+")); return nil },
		local:     func(a netip.Addr) bool { return a.IsLoopback() || a.String() == "192.168.1.5" },
	}
}

func askProxy(p *systemProxy, owner bool, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/system-proxy", strings.NewReader(body))
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sleepOwnerKey{}, owner)))
	return w
}

// The Helper runs as root: whatever it is sent, the system proxy only ever
// points at this computer, on a real port.
func TestSystemProxyTakesOnlyThisComputer(t *testing.T) {
	spy := &proxySpy{}
	p := testSystemProxy(t, spy)
	for _, body := range []string{
		`{"enabled":true,"host":"8.8.8.8","port":7890}`,
		`{"enabled":true,"host":"192.168.1.6","port":7890}`,
		`{"enabled":true,"host":"proxy.example","port":7890}`,
		`{"enabled":true,"host":"localhost","port":7890}`,
		`{"enabled":true,"host":"0.0.0.0","port":7890}`,
		`{"enabled":true,"host":"","port":7890}`,
		`{"enabled":true,"host":"-setwebproxy","port":7890}`,
		`{"enabled":true,"host":"127.0.0.1","port":0}`,
		`{"enabled":true,"host":"127.0.0.1","port":65536}`,
		`{"enabled":true,"host":"127.0.0.1","port":7890,"bypass":["*"]}`,
		`{"enabled":true,"host":"127.0.0.1","port":7890,"service":"Wi-Fi"}`,
		`{"enabled":true,"host":"127.0.0.1","port":7890}{}`,
		`{"host":"127.0.0.1","port":7890}`,
		`{"enabled":false,"host":"8.8.8.8","port":8080}`,
		`not json`,
	} {
		if w := askProxy(p, true, body); w.Code == http.StatusOK {
			t.Errorf("accepted %s", body)
		}
	}
	if w := askProxy(p, false, `{"enabled":true,"host":"127.0.0.1","port":7890}`); w.Code != http.StatusForbidden {
		t.Errorf("not the owner: %d", w.Code)
	}
	if len(spy.set)+len(spy.cleared) != 0 {
		t.Fatalf("changed something: %+v", spy)
	}
	for _, body := range []string{`{"enabled":true,"host":"127.0.0.1","port":7890}`, `{"enabled":true,"host":"192.168.1.5","port":7890}`} {
		if w := askProxy(p, true, body); w.Code != http.StatusOK {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if !slices.Equal(spy.set, []string{"127.0.0.1:7890", "192.168.1.5:7890"}) {
		t.Fatalf("set %v", spy.set)
	}
}

// Off clears Linker's address and the one the Helper set last, also when
// this computer no longer has it (another network); never one it was
// merely told.
func TestSystemProxyClearsOnlyLinkers(t *testing.T) {
	spy := &proxySpy{}
	p := testSystemProxy(t, spy)
	if err := p.set("192.168.1.5", 7890); err != nil {
		t.Fatal(err)
	}
	p.local = netip.Addr.IsLoopback
	if err := p.clear("10.0.0.9", 8080); err != nil {
		t.Fatal(err)
	}
	if err := p.clear("10.0.0.9", 8080); err == nil {
		t.Fatal("cleared an address of another computer")
	}
	if err := p.set("127.0.0.1", 7890); err != nil {
		t.Fatal(err)
	}
	if err := p.clear("127.0.0.1", 7891); err != nil { // the port changed since
		t.Fatal(err)
	}
	if want := []string{"192.168.1.5:7890", "127.0.0.1:7891+127.0.0.1:7890"}; !slices.Equal(spy.cleared, want) {
		t.Fatalf("cleared %v", spy.cleared)
	}
	if _, err := os.Stat(p.recordPath()); !os.IsNotExist(err) {
		t.Fatalf("the record stays: %v", err)
	}
}

// Set on some services only: those are taken back.
func TestSystemProxyTakesBackAHalfSetProxy(t *testing.T) {
	spy := &proxySpy{enableErr: errors.New("one service failed")}
	p := testSystemProxy(t, spy)
	if w := askProxy(p, true, `{"enabled":true,"host":"127.0.0.1","port":7890}`); w.Code == http.StatusOK || !strings.Contains(w.Body.String(), "one service failed") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !slices.Equal(spy.cleared, []string{"127.0.0.1:7890"}) || p.record() != "" {
		t.Fatalf("cleared %v, record %q", spy.cleared, p.record())
	}
}
