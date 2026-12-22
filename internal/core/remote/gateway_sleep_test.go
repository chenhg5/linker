package remote

import (
	"context"
	"errors"
	"github.com/chenhg5/linker/internal/core"
	"net/http"
	"testing"
)

func TestGatewaySleepOldHelper(t *testing.T) {
	c := serve(t, http.NewServeMux())
	if _, err := c.KeepGatewayLid(context.Background()); !errors.Is(err, core.ErrHelperTooOld) {
		t.Fatalf("old Helper: %v", err)
	}
}
