package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/chenhg5/linker/internal/api"
)

func migrateProfile(ctx context.Context, e *Env) (any, error) {
	req := api.ProfileMigration{ID: e.Str("from"), DryRun: dry(e), PreviewID: e.Str("preview")}
	if !req.DryRun && req.PreviewID == "" {
		var preview api.ProfileMigrationResult
		if err := call(ctx, e, http.MethodPost, "/v1/profile/migrate", api.ProfileMigration{ID: req.ID, DryRun: true}, &preview); err != nil {
			return nil, err
		}
		req.PreviewID = preview.PreviewID
	}
	return do[api.ProfileMigrationResult](ctx, e, http.MethodPost, "/v1/profile/migrate", req)
}

func humanDetectedProfiles(w io.Writer, v any) {
	for _, p := range v.(api.ProfileDetection).Profiles {
		status := "ready"
		if p.Reason != "" {
			status = p.Reason
		}
		fmt.Fprintf(w, "%s  %s  %s  %d nodes  %d groups  %s\n", p.ID, p.Software, p.Name, p.Proxies, p.Groups, status)
	}
}

func humanMigratedProfile(w io.Writer, v any) {
	r := v.(api.ProfileMigrationResult)
	humanChange(w, r.Change)
	fmt.Fprintf(w, "%d proxies, %d groups, %d rules\n", r.Proxies, r.Groups, r.Rules)
	if r.PreviewID != "" {
		fmt.Fprintf(w, "preview: %s\n", r.PreviewID)
	}
	for _, d := range r.Dropped {
		fmt.Fprintf(w, "skipped %s: %s\n", d.Item, d.Reason)
	}
}
