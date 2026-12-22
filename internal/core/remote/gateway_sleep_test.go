package remote

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/power"
	"net/http"
	"sync/atomic"
	"testing"
)

func TestGatewaySleepOldHelper(t *testing.T) {
	c := serve(t, http.NewServeMux())
	if _, err := c.KeepGatewayLid(context.Background()); !errors.Is(err, core.ErrHelperTooOld) {
		t.Fatalf("old Helper: %v", err)
	}
}

func TestGatewaySleepReportIsCachedAndHealthIsBounded(t *testing.T) {
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /info", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(infoResp{Running: true, Linker: "fixture", Revision: "revision", Boot: "boot", Sleep: power.LidState{Held: true, Reason: "restore_failed", Detail: "fixture sleep failure"}})
	})
	c := serve(t, mux)
	h, err := c.GatewayPowerHealth(context.Background())
	if err != nil || !h.Running || h.Identity != "fixture/revision/boot" {
		t.Fatalf("health: %+v %v", h, err)
	}
	for i := 0; i < 10; i++ {
		if st := c.GatewaySleepState(); st.Reason != "restore_failed" || !st.Held {
			t.Fatalf("report: %+v", st)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("cached report performed Helper I/O")
	}
}
