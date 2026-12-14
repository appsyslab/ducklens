package feature_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func TestAttachedDBRoutesAndReadWriteGating(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "inventory.duckdb")

	seedDB, err := sql.Open("duckdb", dbPath)
	if err != nil {
		t.Fatalf("open seed duckdb: %v", err)
	}
	if _, err := seedDB.Exec(`
		CREATE TABLE items (id INTEGER, category VARCHAR, qty INTEGER);
		INSERT INTO items VALUES (1, 'books', 10), (2, 'games', 25);
	`); err != nil {
		_ = seedDB.Close()
		t.Fatalf("seed duckdb: %v", err)
	}
	_ = seedDB.Close()

	// Also create a JSONL file to test expanded JSON source creation.
	jsonPath := filepath.Join(tmpDir, "events.jsonl")
	if err := os.WriteFile(jsonPath, []byte("{\"k\":\"a\",\"v\":1}\n{\"k\":\"b\",\"v\":2}\n"), 0o644); err != nil {
		t.Fatalf("write jsonl: %v", err)
	}

	t.Setenv("DUCKLENS_ALLOW_DB_WRITE", "")
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE": "memory",
		"DUCKLENS_ALLOWED_DIRS": tmpDir,
	}))

	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 1. Reserved alias "ws" must be rejected.
	wsAliasRes := authed.PostJSON("/sources", map[string]any{
		"name":        "ws",
		"path":        dbPath,
		"source_type": "local",
		"format":      "duckdb",
	})
	wsAliasRes.AssertStatus(http.StatusUnprocessableEntity)

	// 2. Attached DB on S3 must be rejected.
	s3DBRes := authed.PostJSON("/sources", map[string]any{
		"name":        "remote_db",
		"path":        "s3://bucket/data.duckdb",
		"source_type": "s3",
		"format":      "duckdb",
	})
	s3DBRes.AssertStatus(http.StatusUnprocessableEntity)

	// 3. JSON/NDJSON source auto-detects as "json".
	jsonSrcRes := authed.PostJSON("/sources", map[string]any{
		"name":        "events_json",
		"path":        jsonPath,
		"source_type": "local",
		"format":      "auto",
	})
	jsonSrcRes.AssertStatus(http.StatusCreated)
	var jsonSrc models.DataSource
	if err := json.Unmarshal([]byte(jsonSrcRes.Body), &jsonSrc); err != nil {
		t.Fatalf("unmarshal json source: %v", err)
	}
	if jsonSrc.Format != "json" {
		t.Fatalf("expected format=json, got %q", jsonSrc.Format)
	}

	// 4. Read-write DB attach is blocked on non-loopback requests when DUCKLENS_ALLOW_DB_WRITE is unset.
	// Note: httptest.NewRequest uses RemoteAddr "192.0.2.1:1234" (non-loopback).
	rwBlockedRes := authed.PostJSON("/sources", map[string]any{
		"name":        "inv_rw_blocked",
		"path":        dbPath,
		"source_type": "local",
		"format":      "duckdb",
		"read_only":   false,
	})
	rwBlockedRes.AssertStatus(http.StatusUnprocessableEntity)

	// 5. Default read-only attach succeeds.
	dbSrcRes := authed.PostJSON("/sources", map[string]any{
		"name":        "inv_db",
		"path":        dbPath,
		"source_type": "local",
		"format":      "auto",
	})
	dbSrcRes.AssertStatus(http.StatusCreated)
	var dbSrc models.DataSource
	if err := json.Unmarshal([]byte(dbSrcRes.Body), &dbSrc); err != nil {
		t.Fatalf("unmarshal db source: %v", err)
	}
	if dbSrc.Format != "duckdb" {
		t.Fatalf("expected format=duckdb, got %q", dbSrc.Format)
	}
	if !duckengine.ParseOptions(dbSrc.OptionsJSON).IsReadOnly() {
		t.Fatalf("expected attached db to default to read_only=true, got %s", dbSrc.OptionsJSON)
	}

	// 6. Browse attached DB tables.
	tablesRes := authed.Get(fmt.Sprintf("/sources/%d/tables", dbSrc.ID))
	tablesRes.AssertStatus(http.StatusOK)
	var tablesPayload struct {
		Tables []duckengine.AttachedDBTableInfo `json:"tables"`
	}
	if err := json.Unmarshal([]byte(tablesRes.Body), &tablesPayload); err != nil {
		t.Fatalf("unmarshal tables: %v", err)
	}
	if len(tablesPayload.Tables) != 1 || tablesPayload.Tables[0].Name != "items" {
		t.Fatalf("expected 1 table 'items', got %+v", tablesPayload.Tables)
	}

	// 7. Sample and summarize attached DB table.
	sampleRes := authed.Get(fmt.Sprintf("/sources/%d/tables/sample?schema=main&table=items&limit=10", dbSrc.ID))
	sampleRes.AssertStatus(http.StatusOK)
	if !strings.Contains(sampleRes.Body, `"books"`) {
		t.Fatalf("expected sampled rows to include 'books', got %s", sampleRes.Body)
	}

	sumRes := authed.PostJSON(fmt.Sprintf("/sources/%d/tables/summarize", dbSrc.ID), map[string]any{
		"schema":         "main",
		"table":          "items",
		"sample_percent": 100,
	})
	sumRes.AssertStatus(http.StatusOK)

	// 8. PATCH /sources/{id} read_only=false is blocked without env opt-in, allowed when DUCKLENS_ALLOW_DB_WRITE=true.
	patchBlocked := authed.PatchJSON(fmt.Sprintf("/sources/%d", dbSrc.ID), map[string]any{
		"read_only": false,
	})
	patchBlocked.AssertStatus(http.StatusUnprocessableEntity)

	t.Setenv("DUCKLENS_ALLOW_DB_WRITE", "true")
	patchAllowed := authed.PatchJSON(fmt.Sprintf("/sources/%d", dbSrc.ID), map[string]any{
		"read_only": false,
	})
	patchAllowed.AssertStatus(http.StatusOK)
	var updatedSrc models.DataSource
	if err := json.Unmarshal([]byte(patchAllowed.Body), &updatedSrc); err != nil {
		t.Fatalf("unmarshal patched source: %v", err)
	}
	if duckengine.ParseOptions(updatedSrc.OptionsJSON).IsReadOnly() {
		t.Fatalf("expected read_only=false after PATCH, got %s", updatedSrc.OptionsJSON)
	}
}

func TestExpandedVisualizationsLayoutAndEphemeralCrossFilter(t *testing.T) {
	wsDir := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE":   "local",
		"DUCKDB_WORKSPACES_DIR":   wsDir,
		"DUCKDB_MAX_WORKSPACE_MB": "64",
		"DUCKDB_MIN_FREE_DISK_MB": "1",
	}))

	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{"name": "Viz v0.4 WS"})
	wsRes.AssertStatus(http.StatusCreated)
	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}

	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql": `
			CREATE TABLE metrics (region VARCHAR, channel VARCHAR, revenue DOUBLE, cost DOUBLE, target DOUBLE);
			INSERT INTO metrics VALUES
				('east', 'web', 300, 120, 250),
				('east', 'store', 150, 70, 140),
				('west', 'web', 500, 200, 450);
		`,
	}).AssertStatus(http.StatusOK)

	// 1. Create stacked_bar, scatter, and kpi (no x_column required for kpi).
	stackedRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/visualizations", ws.ID), map[string]any{
		"name":        "Revenue vs Cost",
		"chart_type":  "stacked_bar",
		"sql":         "SELECT region, SUM(revenue) AS revenue, SUM(cost) AS cost FROM metrics GROUP BY region ORDER BY region",
		"x_column":    "region",
		"y_column":    "revenue",
		"config_json": `{"y_columns":["revenue","cost"]}`,
	})
	stackedRes.AssertStatus(http.StatusCreated)
	var stackedViz models.Visualization
	_ = json.Unmarshal([]byte(stackedRes.Body), &stackedViz)

	kpiRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/visualizations", ws.ID), map[string]any{
		"name":        "Total Revenue KPI",
		"chart_type":  "kpi",
		"sql":         "SELECT SUM(revenue) AS total_rev, SUM(target) AS total_target FROM metrics",
		"y_column":    "total_rev",
		"config_json": `{"comparison_column":"total_target","prefix":"$"}`,
	})
	kpiRes.AssertStatus(http.StatusCreated)
	var kpiViz models.Visualization
	_ = json.Unmarshal([]byte(kpiRes.Body), &kpiViz)

	scatterRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/visualizations", ws.ID), map[string]any{
		"name":        "Cost vs Revenue",
		"chart_type":  "scatter",
		"sql":         "SELECT cost, revenue, region FROM metrics",
		"x_column":    "cost",
		"y_column":    "revenue",
		"config_json": `{"color_column":"region"}`,
	})
	scatterRes.AssertStatus(http.StatusCreated)
	var scatterViz models.Visualization
	_ = json.Unmarshal([]byte(scatterRes.Body), &scatterViz)

	// 2. PATCH /visualizations/{id} updates name and config.
	patchVizRes := authed.PatchJSON(fmt.Sprintf("/visualizations/%d", kpiViz.ID), map[string]any{
		"name": "Headline Revenue KPI",
	})
	patchVizRes.AssertStatus(http.StatusOK)
	if !strings.Contains(patchVizRes.Body, "Headline Revenue KPI") {
		t.Fatalf("expected updated name in PATCH response, got %s", patchVizRes.Body)
	}

	// 3. PUT /workspaces/{id}/dashboard/layout persists order & col_span.
	layoutRes := authed.PutJSON(fmt.Sprintf("/workspaces/%d/dashboard/layout", ws.ID), map[string]any{
		"items": []map[string]any{
			{"id": kpiViz.ID, "order": 0, "col_span": 2},
			{"id": stackedViz.ID, "order": 1, "col_span": 1},
			{"id": scatterViz.ID, "order": 2, "col_span": 1},
		},
	})
	layoutRes.AssertStatus(http.StatusOK)
	if !strings.Contains(layoutRes.Body, `\"col_span\":2`) {
		t.Fatalf("expected persisted col_span=2 in layout response, got %s", layoutRes.Body)
	}

	// 4. Baseline dashboard refresh populates all 3 payloads and persists them.
	baseRefresh := authed.PostJSON(fmt.Sprintf("/workspaces/%d/dashboard/refresh", ws.ID), map[string]any{})
	baseRefresh.AssertStatus(http.StatusOK)
	var basePayload struct {
		Visualizations []models.Visualization `json:"visualizations"`
		Errors         map[int64]string       `json:"errors"`
	}
	if err := json.Unmarshal([]byte(baseRefresh.Body), &basePayload); err != nil {
		t.Fatalf("unmarshal base refresh: %v", err)
	}
	if len(basePayload.Errors) != 0 {
		t.Fatalf("unexpected refresh errors: %+v", basePayload.Errors)
	}

	byID := make(map[int64]models.Visualization)
	for _, v := range basePayload.Visualizations {
		byID[v.ID] = v
	}
	if !strings.Contains(byID[stackedViz.ID].DataJSON, `"mode":"multi_series"`) {
		t.Fatalf("expected multi_series payload for stacked_bar, got %s", byID[stackedViz.ID].DataJSON)
	}
	if !strings.Contains(byID[kpiViz.ID].DataJSON, `"mode":"kpi"`) || !strings.Contains(byID[kpiViz.ID].DataJSON, `"value":950`) {
		t.Fatalf("expected kpi payload with value=950, got %s", byID[kpiViz.ID].DataJSON)
	}
	if !strings.Contains(byID[scatterViz.ID].DataJSON, `"mode":"scatter"`) {
		t.Fatalf("expected scatter payload, got %s", byID[scatterViz.ID].DataJSON)
	}

	// 5. Ephemeral cross-filter refresh filters matching cards without persisting to DB.
	cfRefresh := authed.PostJSON(fmt.Sprintf("/workspaces/%d/dashboard/refresh", ws.ID), map[string]any{
		"cross_filters": []map[string]any{
			{"column": "region", "value": "west"},
		},
	})
	cfRefresh.AssertStatus(http.StatusOK)
	var cfPayload struct {
		Visualizations []models.Visualization `json:"visualizations"`
	}
	_ = json.Unmarshal([]byte(cfRefresh.Body), &cfPayload)
	cfByID := make(map[int64]models.Visualization)
	for _, v := range cfPayload.Visualizations {
		cfByID[v.ID] = v
	}
	if strings.Contains(cfByID[stackedViz.ID].DataJSON, `"east"`) || !strings.Contains(cfByID[stackedViz.ID].DataJSON, `"west"`) {
		t.Fatalf("expected cross-filtered stacked_bar to contain only west, got %s", cfByID[stackedViz.ID].DataJSON)
	}

	// Verify DB snapshot was NOT overwritten by the ephemeral cross-filter.
	checkLayout := authed.PutJSON(fmt.Sprintf("/workspaces/%d/dashboard/layout", ws.ID), map[string]any{
		"items": []map[string]any{},
	})
	checkLayout.AssertStatus(http.StatusOK)
	if !strings.Contains(checkLayout.Body, `\"east\"`) {
		t.Fatalf("expected persisted DB snapshot to still include east after ephemeral cross-filter")
	}
}
