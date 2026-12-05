package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/bootstrap"
	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func TestWorkspaceStorageEndpointsInLocalMode(t *testing.T) {
	wsDir := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE":  "local",
		"DUCKDB_WORKSPACES_DIR":  wsDir,
		"DUCKDB_MAX_WORKSPACE_MB": "64",
		"DUCKDB_MIN_FREE_DISK_MB": "1",
	}))

	user := client.Create(factories.User)
	otherUser := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// Create a workspace for the user.
	res := authed.PostJSON("/workspaces", map[string]any{
		"name":        "Analytics",
		"description": "Local DuckDB workspace",
	})
	res.AssertStatus(http.StatusCreated)

	var ws models.Workspace
	if err := json.Unmarshal([]byte(res.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}

	// Create a persistent table inside the workspace via /queries/execute.
	execRes := authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE TABLE metrics AS SELECT 1 AS id, 'ok' AS status",
	})
	execRes.AssertStatus(http.StatusOK)

	// Storage stats should report mode=local and UsedBytes > 0.
	statsRes := authed.Get(fmt.Sprintf("/workspaces/%d/storage", ws.ID))
	statsRes.AssertStatus(http.StatusOK)

	var stats duckengine.StorageStats
	if err := json.Unmarshal([]byte(statsRes.Body), &stats); err != nil {
		t.Fatalf("unmarshal storage stats: %v", err)
	}
	if stats.Mode != "local" || !stats.CanCompact || !stats.CanReset {
		t.Fatalf("unexpected storage stats: %+v", stats)
	}
	if stats.UsedBytes <= 0 {
		t.Fatalf("expected UsedBytes > 0 after CREATE TABLE, got %d", stats.UsedBytes)
	}

	// Compact should succeed and keep data intact.
	compactRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/storage/compact", ws.ID), map[string]any{})
	compactRes.AssertStatus(http.StatusOK)

	verifyRes := authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "SELECT COUNT(*) AS cnt FROM metrics",
	})
	verifyRes.AssertStatus(http.StatusOK)

	// Reset should clear the workspace .duckdb file.
	resetRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/storage/reset", ws.ID), map[string]any{})
	resetRes.AssertStatus(http.StatusOK)

	var afterReset duckengine.StorageStats
	if err := json.Unmarshal([]byte(resetRes.Body), &afterReset); err != nil {
		t.Fatalf("unmarshal reset stats: %v", err)
	}
	if afterReset.UsedBytes != 0 {
		t.Fatalf("expected UsedBytes=0 after reset, got %d", afterReset.UsedBytes)
	}

	// Another user must be denied from inspecting or resetting this workspace's storage (404 via policy).
	otherAuthed := client.ActingAs(&otherUser)
	otherAuthed.Get(fmt.Sprintf("/workspaces/%d/storage", ws.ID)).AssertStatus(http.StatusNotFound)
	otherAuthed.PostJSON(fmt.Sprintf("/workspaces/%d/storage/compact", ws.ID), map[string]any{}).AssertStatus(http.StatusNotFound)
	otherAuthed.PostJSON(fmt.Sprintf("/workspaces/%d/storage/reset", ws.ID), map[string]any{}).AssertStatus(http.StatusNotFound)
}

func TestInvalidStorageModeFailsFast(t *testing.T) {
	opts := bootstrap.Options()
	opts.Env = config.NewEnv(map[string]string{
		"APP_ENV":               "testing",
		"DATABASE_URL":          "sqlite::memory:",
		"DUCKLENS_STORAGE_MODE": "nonexistent_mode",
		"OTEL_SDK_DISABLED":     "true",
	})

	app, err := laravel.New(opts)
	if app != nil {
		_ = app.Close()
	}
	if err == nil {
		t.Fatal("expected laravel.New to fail fast on invalid DUCKLENS_STORAGE_MODE")
	}
	if !strings.Contains(err.Error(), "DUCKLENS_STORAGE_MODE") {
		t.Fatalf("expected error to mention DUCKLENS_STORAGE_MODE, got: %v", err)
	}
}
