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

func TestWorkspaceTableCatalogEndpoints(t *testing.T) {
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
		"name":        "Catalog WS",
		"description": "Persistent workspace catalog test",
	})
	wsRes.AssertStatus(http.StatusCreated)

	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}

	// Create a persistent table and view inside the workspace.
	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE TABLE inventory (sku VARCHAR, qty INTEGER, price DOUBLE); INSERT INTO inventory VALUES ('A1', 10, 12.5), ('B2', 25, 8.0), ('C3', 5, 40.0);",
	}).AssertStatus(http.StatusOK)

	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE VIEW low_stock AS SELECT sku, qty FROM inventory WHERE qty <= 10;",
	}).AssertStatus(http.StatusOK)

	// 1. List persistent tables & views.
	listRes := authed.Get(fmt.Sprintf("/workspaces/%d/tables", ws.ID))
	listRes.AssertStatus(http.StatusOK)

	var listPayload struct {
		Tables      []duckengine.WorkspaceTableInfo `json:"tables"`
		StorageMode string                          `json:"storage_mode"`
	}
	if err := json.Unmarshal([]byte(listRes.Body), &listPayload); err != nil {
		t.Fatalf("unmarshal list tables: %v", err)
	}
	if listPayload.StorageMode != "local" {
		t.Fatalf("expected storage_mode=local, got %q", listPayload.StorageMode)
	}
	if len(listPayload.Tables) != 2 {
		t.Fatalf("expected 2 workspace objects, got %d: %+v", len(listPayload.Tables), listPayload.Tables)
	}

	// 2. /schema?workspace_id=... should include persistent workspace tables for autocomplete.
	schemaRes := authed.Get(fmt.Sprintf("/schema?workspace_id=%d", ws.ID))
	schemaRes.AssertStatus(http.StatusOK)
	var schemaPayload struct {
		Tables map[string][]string `json:"tables"`
	}
	if err := json.Unmarshal([]byte(schemaRes.Body), &schemaPayload); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	if cols, ok := schemaPayload.Tables["inventory"]; !ok || len(cols) != 3 {
		t.Fatalf("expected inventory with 3 cols in /schema, got %v", schemaPayload.Tables)
	}

	// 3. Sample persistent table.
	sampleRes := authed.Get(fmt.Sprintf("/workspaces/%d/tables/sample?schema=main&table=inventory&limit=2&offset=0", ws.ID))
	sampleRes.AssertStatus(http.StatusOK)
	var sampleData duckengine.QueryResult
	if err := json.Unmarshal([]byte(sampleRes.Body), &sampleData); err != nil {
		t.Fatalf("unmarshal sample: %v", err)
	}
	if sampleData.RowCount != 2 {
		t.Fatalf("expected 2 sampled rows, got %d", sampleData.RowCount)
	}

	// 4. Summarize persistent table.
	sumRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/tables/summarize", ws.ID), map[string]any{
		"schema":         "main",
		"table":          "inventory",
		"sample_percent": 100,
	})
	sumRes.AssertStatus(http.StatusOK)
	var sumData duckengine.SummaryResult
	if err := json.Unmarshal([]byte(sumRes.Body), &sumData); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if len(sumData.Columns) != 3 {
		t.Fatalf("expected 3 summary columns, got %d", len(sumData.Columns))
	}

	// 5. Authorization: another user must be denied (404 via policy).
	otherAuthed := client.ActingAs(&otherUser)
	otherAuthed.Get(fmt.Sprintf("/workspaces/%d/tables", ws.ID)).AssertStatus(http.StatusNotFound)
	otherAuthed.Get(fmt.Sprintf("/workspaces/%d/tables/sample?schema=main&table=inventory", ws.ID)).AssertStatus(http.StatusNotFound)
	otherAuthed.PostJSON(fmt.Sprintf("/workspaces/%d/tables/summarize", ws.ID), map[string]any{
		"schema": "main",
		"table":  "inventory",
	}).AssertStatus(http.StatusNotFound)
	otherAuthed.Delete(fmt.Sprintf("/workspaces/%d/tables?schema=main&table=inventory&type=TABLE", ws.ID)).AssertStatus(http.StatusNotFound)

	// 6. Drop view and table.
	authed.Delete(fmt.Sprintf("/workspaces/%d/tables?schema=main&table=low_stock&type=VIEW", ws.ID)).AssertStatus(http.StatusOK)
	authed.Delete(fmt.Sprintf("/workspaces/%d/tables?schema=main&table=inventory&type=TABLE", ws.ID)).AssertStatus(http.StatusOK)

	afterDropRes := authed.Get(fmt.Sprintf("/workspaces/%d/tables", ws.ID))
	afterDropRes.AssertStatus(http.StatusOK)
	var afterDrop struct {
		Tables []duckengine.WorkspaceTableInfo `json:"tables"`
	}
	if err := json.Unmarshal([]byte(afterDropRes.Body), &afterDrop); err != nil {
		t.Fatalf("unmarshal after drop: %v", err)
	}
	if len(afterDrop.Tables) != 0 {
		t.Fatalf("expected 0 tables after drop, got %d", len(afterDrop.Tables))
	}
}

func TestWorkspaceTableCatalogInMemoryMode(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE": "memory",
	}))

	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name": "Memory WS",
	})
	wsRes.AssertStatus(http.StatusCreated)
	var ws models.Workspace
	_ = json.Unmarshal([]byte(wsRes.Body), &ws)

	res := authed.Get(fmt.Sprintf("/workspaces/%d/tables", ws.ID))
	res.AssertStatus(http.StatusOK)
	var payload struct {
		Tables      []duckengine.WorkspaceTableInfo `json:"tables"`
		StorageMode string                          `json:"storage_mode"`
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("unmarshal memory tables: %v", err)
	}
	if payload.StorageMode != "memory" || len(payload.Tables) != 0 {
		t.Fatalf("unexpected memory mode payload: %+v", payload)
	}
}
