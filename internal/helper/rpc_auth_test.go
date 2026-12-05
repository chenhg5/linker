package helper

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/core/remote"
)

type forbiddenBody struct{ t *testing.T }

func (b forbiddenBody) Read([]byte) (int, error) {
	b.t.Error("unauthenticated body decoded")
	return 0, errors.New("forbidden read")
}

func TestEveryPrivilegedRouteRejectsBeforeBodyOrCore(t *testing.T) {
	// Includes inspection, network probes and the routes omitted from the
	// review's examples. A nil Core makes any accidental dispatch fail loudly.
	f := &filtered{requireConfigAuth: true}
	h := remote.Handler(f)
	for _, path := range []string{"/check", "/start", "/stop", "/groups", "/select", "/test", "/totals", "/connections", "/closed", "/logs", "/close", "/fetch", "/probe", "/dns", "/download", "/network-state"} {
		for _, kind := range []string{"missing", "pending", "failed", "closed"} {
			t.Run(path+"/"+kind, func(t *testing.T) {
				ctx := context.Background()
				a := newConfigAuth()
				defer a.close()
				if kind != "missing" {
					ctx = context.WithValue(ctx, configAuthKey{}, a)
				}
				if kind == "failed" {
					a.fail()
				}
				if kind == "closed" {
					if err := a.complete(&testConfigPeer{}); err != nil {
						t.Fatal(err)
					}
					a.close()
				}
				r := httptest.NewRequest("POST", path, forbiddenBody{t: t}).WithContext(ctx)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != 500 || !strings.Contains(w.Body.String(), errConfigAuth.Error()) {
					t.Fatalf("route bypassed lease: %d %s", w.Code, w.Body.String())
				}
			})
		}
	}
}

func TestLegacyHealthIsExplicitAndReadOnly(t *testing.T) {
	f := &filtered{Core: &fakeCore{}, requireConfigAuth: true}
	w := httptest.NewRecorder()
	remote.Handler(f).ServeHTTP(w, httptest.NewRequest("POST", "/info", forbiddenBody{t: t}))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Name":"fake"`) {
		t.Fatalf("legacy health changed: %d %s", w.Code, w.Body.String())
	}
}

type blockingStopCore struct {
	fakeCore
	entered, finish chan struct{}
}

func (c *blockingStopCore) Stop() error {
	close(c.entered)
	<-c.finish
	return nil
}

func TestRPCLeaseSurvivesDisconnectAndCancellation(t *testing.T) {
	ctx, auth, peer := authenticatedTestContext(t, "stop-owner")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c := &blockingStopCore{entered: make(chan struct{}), finish: make(chan struct{})}
	f := &filtered{Core: c, requireConfigAuth: true, flush: func() {}, dir: t.TempDir(), home: t.TempDir()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		remote.Handler(f).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/stop", nil).WithContext(ctx))
	}()
	<-c.entered
	cancel()
	auth.close()
	if peer.closes.Load() != 0 {
		t.Error("disconnect closed an in-flight Stop's peer")
	}
	close(c.finish)
	<-done
	if peer.closes.Load() != 1 {
		t.Fatal("completed RPC leaked its peer")
	}
}
