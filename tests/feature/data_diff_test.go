package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func TestDataDiffEndpoints(t *testing.T) {
	wsDir := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE":   "local",
		"DUCKDB_WORKSPACES_DIR":   wsDir,
		"DUCKDB_MAX_WORKSPACE_MB": "64",
		"DUCKDB_MIN_FREE_DISK_MB": "1",
	}))

	user := client.Create(factories.User)
	otherUser := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name":        "Diff WS",
		"description": "Data diff feature test",
	})
	wsRes.AssertStatus(http.StatusCreated)

	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}

	// Create a workspace table as the right target.
	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE TABLE target_right AS SELECT * FROM (VALUES (1, 'a', 10), (2, 'b', 99), (4, 'd', 40)) AS t(id, name, val);",
	}).AssertStatus(http.StatusOK)

	// 1. Run data diff (SQL vs workspace_table).
	runRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/diffs/run", ws.ID), map[string]any{
		"left": map[string]any{
			"kind": "sql",
			"sql":  "SELECT * FROM (VALUES (1, 'a', 10), (2, 'b', 20), (3, 'c', 30)) AS t(id, name, val)",
		},
		"right": map[string]any{
			"kind":   "workspace_table",
			"schema": "main",
			"table":  "target_right",
		},
		"key_columns": []string{"id"},
		"sample_pct":  100,
	})
	runRes.AssertStatus(http.StatusOK)

	var runPayload struct {
		Result duckengine.DiffResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(runRes.Body), &runPayload); err != nil {
		t.Fatalf("unmarshal diff run response: %v", err)
	}
	if runPayload.Result.LeftOnlyCount != 1 || runPayload.Result.RightOnlyCount != 1 ||
		runPayload.Result.ChangedRowCount != 1 || runPayload.Result.UnchangedRowCount != 1 {
		t.Fatalf("unexpected diff counts: %+v", runPayload.Result)
	}

	// 2. Save data diff definition.
	saveRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/diffs", ws.ID), map[string]any{
		"name":              "SQL vs target_right",
		"left_target_json":  `{"kind":"sql","sql":"SELECT 1 AS id"}`,
		"right_target_json": `{"kind":"workspace_table","schema":"main","table":"target_right"}`,
		"key_columns_json":  `["id"]`,
		"sample_pct":        100,
	})
	saveRes.AssertStatus(http.StatusCreated)

	var saved models.DataDiff
	if err := json.Unmarshal([]byte(saveRes.Body), &saved); err != nil {
		t.Fatalf("unmarshal saved diff: %v", err)
	}
	if saved.ID == 0 || saved.Name != "SQL vs target_right" {
		t.Fatalf("unexpected saved diff: %+v", saved)
	}

	// 3. Cross-user authorization check.
	otherAuthed := client.ActingAs(&otherUser)
	otherAuthed.PostJSON(fmt.Sprintf("/workspaces/%d/diffs/run", ws.ID), map[string]any{
		"left":        map[string]any{"kind": "sql", "sql": "SELECT 1 AS id"},
		"right":       map[string]any{"kind": "sql", "sql": "SELECT 1 AS id"},
		"key_columns": []string{"id"},
	}).AssertStatus(http.StatusNotFound)

	otherAuthed.DeleteJSON(fmt.Sprintf("/diffs/%d", saved.ID), nil).AssertStatus(http.StatusNotFound)

	// 4. Owner can delete saved diff.
	authed.DeleteJSON(fmt.Sprintf("/diffs/%d", saved.ID), nil).AssertStatus(http.StatusOK)
}
