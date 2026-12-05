package feature_test

import (
	"encoding/json"
	"testing"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/telemetry"
	"github.com/appsyslab/ducklens/tests"
)

func TestObservabilityAdminPagePolicyAndTelemetryRecording(t *testing.T) {
	// Ensure the test starts with an explicit empty allowlist independent of local .env.
	t.Setenv("DUCKLENS_ADMIN_EMAILS", "")
	client := tests.New(t)

	// 1. Guests are redirected to login.
	client.Get("/admin/observability").AssertRedirect("/login")

	// 2. Signed-in user can access /admin/observability and snapshot JSON when DUCKLENS_ADMIN_EMAILS is unset.
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	authed.Get("/admin/observability").AssertOK()

	// 3. Execute a DuckDB query and restart a Python kernel to verify structured telemetry capture.
	authed.PostJSON("/queries/execute", map[string]any{
		"sql": "SELECT 42 AS answer",
	}).AssertOK()

	authed.PostJSON("/notebooks/restart-kernel", map[string]any{
		"workspace_id": 1,
	}).AssertOK()

	snapRes := authed.Get("/admin/observability/snapshot")
	snapRes.AssertOK()

	var snap telemetry.TelemetrySnapshot
	if err := json.Unmarshal([]byte(snapRes.Body), &snap); err != nil {
		t.Fatalf("decoding telemetry snapshot: %v", err)
	}
	if snap.Stats.TotalQueries < 1 {
		t.Fatalf("expected total_queries >= 1, got %d", snap.Stats.TotalQueries)
	}
	if snap.Stats.KernelRestarts < 1 {
		t.Fatalf("expected kernel_restarts >= 1, got %d", snap.Stats.KernelRestarts)
	}
	if len(snap.Events) == 0 {
		t.Fatalf("expected at least 1 recorded telemetry event (kernel_restart)")
	}

	// 4. Clearing events empties the ring buffer.
	clearRes := authed.PostJSON("/admin/observability/clear", map[string]any{})
	clearRes.AssertOK()
	var cleared telemetry.TelemetrySnapshot
	if err := json.Unmarshal([]byte(clearRes.Body), &cleared); err != nil {
		t.Fatalf("decoding cleared snapshot: %v", err)
	}
	if len(cleared.Events) != 0 {
		t.Fatalf("expected 0 events after clear, got %d", len(cleared.Events))
	}

	// 5. DUCKLENS_ADMIN_EMAILS enforces policies.ViewObservability().
	t.Setenv("DUCKLENS_ADMIN_EMAILS", "admin@example.com")
	authed.Get("/admin/observability/snapshot").AssertForbidden()

	t.Setenv("DUCKLENS_ADMIN_EMAILS", user.Email)
	authed.Get("/admin/observability/snapshot").AssertOK()
}
