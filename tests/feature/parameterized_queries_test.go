package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func TestParameterizedQueriesAndDashboardRefresh(t *testing.T) {
	wsDir := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE":   "local",
		"DUCKDB_WORKSPACES_DIR":   wsDir,
		"DUCKDB_MAX_WORKSPACE_MB": "64",
		"DUCKDB_MIN_FREE_DISK_MB": "1",
	}))

	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name": "Params WS",
	})
	wsRes.AssertStatus(http.StatusCreated)
	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}

	// Seed a persistent table in the workspace.
	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE TABLE sales (region VARCHAR, day DATE, amount DOUBLE, active BOOLEAN); INSERT INTO sales VALUES ('east', '2026-01-10', 100.0, true), ('east', '2026-02-15', 250.0, true), ('west', '2026-02-20', 400.0, false);",
	}).AssertStatus(http.StatusOK)

	// 1. Execute parameterized query with string, number, boolean, date, and identifier params.
	execRes := authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "SELECT {{col|identifier:region}} AS r, SUM(amount) AS total FROM sales WHERE region = {{region}} AND amount >= {{min_amt|number:50}} AND active = {{is_active|boolean:true}} AND day >= {{since|date:2026-01-01}} GROUP BY 1",
		"params": []duckengine.QueryParam{
			{Name: "region", Type: "string", Value: "east"},
			{Name: "min_amt", Type: "number", Value: "150"},
		},
	})
	execRes.AssertStatus(http.StatusOK)

	var execPayload struct {
		Result duckengine.QueryResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(execRes.Body), &execPayload); err != nil {
		t.Fatalf("unmarshal exec result: %v", err)
	}
	if execPayload.Result.RowCount != 1 {
		t.Fatalf("expected 1 row, got %d", execPayload.Result.RowCount)
	}

	// 2. Missing required parameter should return 422.
	badRes := authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "SELECT * FROM sales WHERE region = {{region}}",
	})
	badRes.AssertStatus(http.StatusUnprocessableEntity)

	// 3. Summarize with parameters.
	sumRes := authed.PostJSON("/queries/summarize", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "SELECT region, amount FROM sales WHERE region = {{region}}",
		"params": []duckengine.QueryParam{
			{Name: "region", Type: "string", Value: "east"},
		},
	})
	sumRes.AssertStatus(http.StatusOK)

	// 4. Export CSV with parameters.
	expRes := authed.PostJSON("/queries/export", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "SELECT region, amount FROM sales WHERE region = {{region}}",
		"format":       "csv",
		"params": []duckengine.QueryParam{
			{Name: "region", Type: "string", Value: "west"},
		},
	})
	expRes.AssertStatus(http.StatusOK)
	if !strings.Contains(expRes.Body, "west") || strings.Contains(expRes.Body, "east") {
		t.Fatalf("unexpected exported CSV body: %s", expRes.Body)
	}

	// 5. Save query with params_json.
	savedParamsJSON := `[{"name":"region","type":"string","value":"east"}]`
	sqRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/saved-queries", ws.ID), map[string]any{
		"name":        "Regional Sales",
		"sql":         "SELECT region, SUM(amount) AS total FROM sales WHERE region = {{region}} GROUP BY 1",
		"params_json": savedParamsJSON,
	})
	sqRes.AssertStatus(http.StatusCreated)
	var sq models.SavedQuery
	if err := json.Unmarshal([]byte(sqRes.Body), &sq); err != nil {
		t.Fatalf("unmarshal saved query: %v", err)
	}
	if sq.ParamsJSON != savedParamsJSON {
		t.Fatalf("expected saved params_json=%s, got %s", savedParamsJSON, sq.ParamsJSON)
	}

	// 6. Save visualization with params_json and refresh dashboard with override params.
	vizRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/visualizations", ws.ID), map[string]any{
		"name":        "Sales By Region",
		"chart_type":  "bar",
		"sql":         "SELECT region, SUM(amount) AS total FROM sales WHERE region = {{region}} GROUP BY 1",
		"params_json": `[{"name":"region","type":"string","value":"east"}]`,
		"x_column":    "region",
		"y_column":    "total",
		"data_json":   "[]",
	})
	vizRes.AssertStatus(http.StatusCreated)

	refreshRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/dashboard/refresh", ws.ID), map[string]any{
		"params": []duckengine.QueryParam{
			{Name: "region", Type: "string", Value: "west"},
		},
	})
	refreshRes.AssertStatus(http.StatusOK)

	var refreshPayload struct {
		Visualizations []models.Visualization `json:"visualizations"`
		Errors         map[int64]string       `json:"errors"`
	}
	if err := json.Unmarshal([]byte(refreshRes.Body), &refreshPayload); err != nil {
		t.Fatalf("unmarshal dashboard refresh: %v", err)
	}
	if len(refreshPayload.Errors) != 0 {
		t.Fatalf("expected no dashboard refresh errors, got %+v", refreshPayload.Errors)
	}
	if len(refreshPayload.Visualizations) != 1 {
		t.Fatalf("expected 1 visualization, got %d", len(refreshPayload.Visualizations))
	}
	if !strings.Contains(refreshPayload.Visualizations[0].DataJSON, `"west"`) ||
		!strings.Contains(refreshPayload.Visualizations[0].DataJSON, `400`) {
		t.Fatalf("expected refreshed visualization to reflect overridden param west/400, got %s", refreshPayload.Visualizations[0].DataJSON)
	}
}
