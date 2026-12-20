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

func TestContractEndpoints(t *testing.T) {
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
		"name":        "Contracts WS",
		"description": "Data contracts feature test",
	})
	wsRes.AssertStatus(http.StatusCreated)

	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}

	// Seed a workspace table to test against.
	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE TABLE orders_tbl AS SELECT * FROM (VALUES (1, 'open', 10.0), (2, 'closed', 25.0), (3, 'open', 40.0)) AS t(order_id, status, total);",
	}).AssertStatus(http.StatusOK)

	// 1. Generate contract YAML from a SummaryResult.
	genRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/contracts/generate", ws.ID), map[string]any{
		"name": "Orders Contract",
		"target": map[string]any{
			"kind":   "workspace_table",
			"schema": "main",
			"table":  "orders_tbl",
		},
		"summary": map[string]any{
			"columns": []map[string]any{
				{
					"column_name":     "order_id",
					"column_type":     "INTEGER",
					"count":           "3",
					"approx_unique":   "3",
					"null_percentage": "0",
					"min":             "1",
					"max":             "3",
				},
				{
					"column_name":     "status",
					"column_type":     "VARCHAR",
					"count":           "3",
					"approx_unique":   "2",
					"null_percentage": "0",
					"top_values": []map[string]any{
						{"value": "open", "count": 2, "pct": 66.7},
						{"value": "closed", "count": 1, "pct": 33.3},
					},
				},
				{
					"column_name":     "total",
					"column_type":     "DECIMAL(3,1)",
					"count":           "3",
					"approx_unique":   "3",
					"null_percentage": "0",
					"min":             "10.0",
					"max":             "40.0",
				},
			},
		},
	})
	genRes.AssertStatus(http.StatusOK)

	var genPayload struct {
		Spec duckengine.ContractSpec `json:"spec"`
		YAML string                  `json:"yaml"`
	}
	if err := json.Unmarshal([]byte(genRes.Body), &genPayload); err != nil {
		t.Fatalf("unmarshal generate response: %v", err)
	}
	if genPayload.YAML == "" || genPayload.Spec.APIVersion != "v3.0.1" {
		t.Fatalf("unexpected generate payload: %+v", genPayload)
	}

	// 2. Store contract.
	storeRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/contracts", ws.ID), map[string]any{
		"name":      "Orders Contract",
		"yaml_spec": genPayload.YAML,
	})
	storeRes.AssertStatus(http.StatusCreated)

	var contract models.Contract
	if err := json.Unmarshal([]byte(storeRes.Body), &contract); err != nil {
		t.Fatalf("unmarshal contract: %v", err)
	}
	if contract.ID == 0 || contract.Name != "Orders Contract" {
		t.Fatalf("unexpected stored contract: %+v", contract)
	}

	// 3. Reject invalid YAML on store.
	authed.PostJSON(fmt.Sprintf("/workspaces/%d/contracts", ws.ID), map[string]any{
		"name":      "Bad Contract",
		"yaml_spec": ":::invalid: yaml: [",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// 4. Run contract (expects passing).
	runRes := authed.PostJSON(fmt.Sprintf("/contracts/%d/run", contract.ID), nil)
	runRes.AssertStatus(http.StatusOK)

	var runPayload struct {
		Contract models.Contract              `json:"contract"`
		Run      models.ContractRun           `json:"run"`
		Result   duckengine.ContractRunResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(runRes.Body), &runPayload); err != nil {
		t.Fatalf("unmarshal run response: %v", err)
	}
	if !runPayload.Result.Passed || runPayload.Contract.LastStatus != "passed" || runPayload.Run.RowCount != 3 {
		t.Fatalf("unexpected contract run result: %+v", runPayload)
	}

	// 5. List runs.
	runsRes := authed.Get(fmt.Sprintf("/contracts/%d/runs", contract.ID))
	runsRes.AssertStatus(http.StatusOK)

	var runsPayload struct {
		Runs []models.ContractRun `json:"runs"`
	}
	if err := json.Unmarshal([]byte(runsRes.Body), &runsPayload); err != nil {
		t.Fatalf("unmarshal runs response: %v", err)
	}
	if len(runsPayload.Runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runsPayload.Runs))
	}

	// 6. Update contract to add a failing quality rule and re-run.
	failingYAML := genPayload.YAML + "\nquality:\n  - name: no_large_total\n    sql: SELECT 1 FROM {{target}} WHERE total > 30\n    severity: error\n"
	authed.PutJSON(fmt.Sprintf("/contracts/%d", contract.ID), map[string]any{
		"name":      "Orders Contract v2",
		"yaml_spec": failingYAML,
	}).AssertStatus(http.StatusOK)

	failRunRes := authed.PostJSON(fmt.Sprintf("/contracts/%d/run", contract.ID), nil)
	failRunRes.AssertStatus(http.StatusOK)
	var failPayload struct {
		Contract models.Contract              `json:"contract"`
		Result   duckengine.ContractRunResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(failRunRes.Body), &failPayload); err != nil {
		t.Fatalf("unmarshal fail run response: %v", err)
	}
	if failPayload.Result.Passed || failPayload.Contract.LastStatus != "failed" || failPayload.Result.ErrorCount != 1 {
		t.Fatalf("expected failed run, got %+v", failPayload)
	}

	// 7. Cross-user authorization checks.
	otherAuthed := client.ActingAs(&otherUser)
	otherAuthed.PostJSON(fmt.Sprintf("/contracts/%d/run", contract.ID), nil).AssertStatus(http.StatusNotFound)
	otherAuthed.Get(fmt.Sprintf("/contracts/%d/runs", contract.ID)).AssertStatus(http.StatusNotFound)
	otherAuthed.PutJSON(fmt.Sprintf("/contracts/%d", contract.ID), map[string]any{"yaml_spec": failingYAML}).AssertStatus(http.StatusNotFound)
	otherAuthed.DeleteJSON(fmt.Sprintf("/contracts/%d", contract.ID), nil).AssertStatus(http.StatusNotFound)

	// 8. Owner can delete.
	authed.DeleteJSON(fmt.Sprintf("/contracts/%d", contract.ID), nil).AssertStatus(http.StatusOK)
}
