package feature_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/commands"
	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/handlers/ai"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func createSmokeWorkspace(t *testing.T, authed *laraveltest.Client, name string) models.Workspace {
	t.Helper()
	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name":        name,
		"description": "V1 smoke suite workspace",
	})
	wsRes.AssertStatus(http.StatusCreated)

	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("unmarshal workspace: %v", err)
	}
	return ws
}

func newSmokeClient(t *testing.T) (*laraveltest.Client, *laraveltest.Client, models.User) {
	t.Helper()
	wsDir := t.TempDir()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_STORAGE_MODE":   "local",
		"DUCKDB_WORKSPACES_DIR":   wsDir,
		"DUCKDB_MAX_WORKSPACE_MB": "64",
		"DUCKDB_MIN_FREE_DISK_MB": "1",
	}))
	user := client.Create(factories.User)
	return client, client.ActingAs(&user), user
}

func TestV1SmokeFileUploadAndQuery(t *testing.T) {
	_, authed, user := newSmokeClient(t)
	ws := createSmokeWorkspace(t, authed, "Upload Smoke WS")

	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join("storage", "app", "private", "uploads", fmt.Sprintf("user_%d", user.ID)))
	})

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("workspace_id", fmt.Sprintf("%d", ws.ID)); err != nil {
		t.Fatalf("write workspace_id field: %v", err)
	}
	fw, err := mw.CreateFormFile("file", "smoke_orders.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	csvContent := "order_id,customer,amount\n1,alice,10.5\n2,bob,20.0\n3,carol,30.5\n"
	if _, err := io.WriteString(fw, csvContent); err != nil {
		t.Fatalf("write csv content: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	uploadRes := authed.PostBody("/sources/upload", mw.FormDataContentType(), body.Bytes())
	uploadRes.AssertStatus(http.StatusCreated)

	var uploadPayload struct {
		Source  models.DataSource   `json:"source"`
		Sources []models.DataSource `json:"sources"`
	}
	if err := json.Unmarshal([]byte(uploadRes.Body), &uploadPayload); err != nil {
		t.Fatalf("unmarshal upload response: %v (body: %s)", err, uploadRes.Body)
	}
	src := uploadPayload.Source
	if src.ID == 0 || src.Format != "csv" || src.WorkspaceID == nil || *src.WorkspaceID != ws.ID {
		t.Fatalf("unexpected uploaded source: %+v", src)
	}
	if _, err := os.Stat(src.Path); err != nil {
		t.Fatalf("expected uploaded file at %q: %v", src.Path, err)
	}

	queryRes := authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          fmt.Sprintf("SELECT COUNT(*) AS cnt, SUM(amount) AS total FROM %s", src.Name),
	})
	queryRes.AssertStatus(http.StatusOK)

	var queryPayload struct {
		Result duckengine.QueryResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(queryRes.Body), &queryPayload); err != nil {
		t.Fatalf("unmarshal query result: %v (body: %s)", err, queryRes.Body)
	}
	qr := queryPayload.Result
	if qr.RowCount != 1 || len(qr.Rows) != 1 || len(qr.Rows[0]) != 2 {
		t.Fatalf("unexpected query result shape: %+v", qr)
	}
	if got := fmt.Sprint(qr.Rows[0][0]); got != "3" {
		t.Fatalf("expected count=3, got %v", qr.Rows[0][0])
	}
	if got := fmt.Sprint(qr.Rows[0][1]); got != "61" {
		t.Fatalf("expected total=61, got %v", qr.Rows[0][1])
	}
}

func TestV1SmokeAIAnalyst(t *testing.T) {
	_, authed, _ := newSmokeClient(t)
	ws := createSmokeWorkspace(t, authed, "AI Smoke WS")

	// Seed a table with a sentinel value that must never leave the machine when allow_row_data=false.
	const sentinelEmail = "alice-secret-sentinel@example.test"
	seedSQL := fmt.Sprintf(
		"CREATE TABLE sensitive_orders AS SELECT * FROM (VALUES (1, '%s', 42.5), (2, 'bob-secret@example.test', 17.5)) AS t(id, secret_email, amount);",
		sentinelEmail,
	)
	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          seedSQL,
	}).AssertStatus(http.StatusOK)

	var (
		mu       sync.Mutex
		chatCall int
		seenBody []string
	)
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		mu.Lock()
		bodyStr := string(raw)
		seenBody = append(seenBody, bodyStr)
		callNum := chatCall
		chatCall++
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if callNum == 0 {
			// Request tool calls to verify row-data redaction on the follow-up turn.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{
					map[string]any{
						"message": map[string]any{
							"role": "assistant",
							"tool_calls": []any{
								map[string]any{
									"id":   "tc_sql",
									"type": "function",
									"function": map[string]any{
										"name":      "run_sql",
										"arguments": `{"sql":"SELECT id, secret_email, amount FROM sensitive_orders"}`,
									},
								},
								map[string]any{
									"id":   "tc_sum",
									"type": "function",
									"function": map[string]any{
										"name":      "summarize_source",
										"arguments": `{"target_type":"workspace_table","name":"sensitive_orders"}`,
									},
								},
							},
						},
					},
				},
			})
			return
		}
		if callNum == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{
					map[string]any{
						"message": map[string]any{
							"role":    "assistant",
							"content": "Here is the aggregate query:\n```sql\nSELECT COUNT(*) AS cnt, SUM(amount) AS total FROM sensitive_orders\n```",
						},
					},
				},
			})
			return
		}
		// Third call is /ai/fix-sql.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{
				map[string]any{
					"message": map[string]any{
						"role":    "assistant",
						"content": "Column `amnt` should be `amount`.\n```sql\nSELECT amount FROM sensitive_orders\n```",
					},
				},
			},
		})
	}))
	defer mockLLM.Close()

	// 1. Loopback ollama chat flow with allow_row_data=false.
	chatRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/ai/chat", ws.ID), map[string]any{
		"config": map[string]any{
			"provider":       "ollama",
			"base_url":       mockLLM.URL + "/v1",
			"model":          "llama3.1",
			"allow_row_data": false,
		},
		"messages": []map[string]any{
			{"role": "user", "content": "Summarize sensitive_orders without leaking rows."},
		},
	})
	chatRes.AssertStatus(http.StatusOK)

	var chatResp ai.AIChatResponse
	if err := json.Unmarshal([]byte(chatRes.Body), &chatResp); err != nil {
		t.Fatalf("unmarshal ai chat response: %v (body: %s)", err, chatRes.Body)
	}
	if chatResp.Provider != "ollama" || chatResp.Model != "llama3.1" {
		t.Fatalf("unexpected provider/model: %+v", chatResp)
	}
	if len(chatResp.ToolCalls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(chatResp.ToolCalls))
	}
	if !strings.Contains(chatResp.SuggestedSQL, "SELECT COUNT(*) AS cnt, SUM(amount) AS total FROM sensitive_orders") {
		t.Fatalf("unexpected suggested_sql: %q", chatResp.SuggestedSQL)
	}
	if !strings.Contains(chatResp.ToolCalls[0].ResultJSON, "row data withheld") {
		t.Fatalf("expected run_sql tool output to note withheld rows, got %s", chatResp.ToolCalls[0].ResultJSON)
	}

	// Verify the mock server never received sentinel row data in any turn.
	mu.Lock()
	chatTurn2 := ""
	if len(seenBody) >= 2 {
		chatTurn2 = seenBody[1]
	}
	mu.Unlock()
	if chatTurn2 == "" {
		t.Fatalf("expected at least 2 LLM calls during chat tool loop")
	}
	if strings.Contains(chatTurn2, sentinelEmail) || strings.Contains(chatTurn2, "bob-secret@example.test") {
		t.Fatalf("row data leaked to LLM when allow_row_data=false: %s", chatTurn2)
	}

	// 2. Loopback ollama fix-sql flow.
	fixRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/ai/fix-sql", ws.ID), map[string]any{
		"config": map[string]any{
			"provider": "ollama",
			"base_url": mockLLM.URL + "/v1",
			"model":    "llama3.1",
		},
		"sql":           "SELECT amnt FROM sensitive_orders",
		"error_message": `Binder Error: Referenced column "amnt" not found`,
	})
	fixRes.AssertStatus(http.StatusOK)

	var fixResp ai.AIChatResponse
	if err := json.Unmarshal([]byte(fixRes.Body), &fixResp); err != nil {
		t.Fatalf("unmarshal ai fix-sql response: %v (body: %s)", err, fixRes.Body)
	}
	if fixResp.SuggestedSQL != "SELECT amount FROM sensitive_orders" {
		t.Fatalf("unexpected fix-sql suggested_sql: %q", fixResp.SuggestedSQL)
	}
	if !strings.Contains(fixResp.Explanation, "amnt") {
		t.Fatalf("unexpected fix-sql explanation: %q", fixResp.Explanation)
	}

	mu.Lock()
	if len(seenBody) < 3 {
		mu.Unlock()
		t.Fatalf("expected 3rd LLM call for fix-sql, got %d", len(seenBody))
	}
	fixBody := seenBody[2]
	mu.Unlock()
	if strings.Contains(fixBody, sentinelEmail) {
		t.Fatalf("row data leaked to LLM during fix-sql: %s", fixBody)
	}

	// 3. Reject non-loopback ollama URLs on both endpoints.
	for _, badURL := range []string{"http://10.0.0.5:11434/v1", "https://example.com/v1"} {
		authed.PostJSON(fmt.Sprintf("/workspaces/%d/ai/chat", ws.ID), map[string]any{
			"config": map[string]any{
				"provider": "ollama",
				"base_url": badURL,
			},
			"messages": []map[string]any{
				{"role": "user", "content": "hi"},
			},
		}).AssertStatus(http.StatusUnprocessableEntity)

		authed.PostJSON(fmt.Sprintf("/workspaces/%d/ai/fix-sql", ws.ID), map[string]any{
			"config": map[string]any{
				"provider": "ollama",
				"base_url": badURL,
			},
			"sql":           "SELECT 1",
			"error_message": "syntax error",
		}).AssertStatus(http.StatusUnprocessableEntity)
	}
}

func TestV1SmokeContractsAndCLI(t *testing.T) {
	_, authed, _ := newSmokeClient(t)
	ws := createSmokeWorkspace(t, authed, "Contracts CLI Smoke WS")

	// Part A: HTTP contract generate -> create -> run round-trip.
	authed.PostJSON("/queries/execute", map[string]any{
		"workspace_id": ws.ID,
		"sql":          "CREATE TABLE smoke_events AS SELECT * FROM (VALUES (1, 'ok', 10), (2, 'ok', 20), (3, 'warn', 30)) AS t(id, status, latency_ms);",
	}).AssertStatus(http.StatusOK)

	genRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/contracts/generate", ws.ID), map[string]any{
		"name": "Smoke Events Contract",
		"target": map[string]any{
			"kind":   "workspace_table",
			"schema": "main",
			"table":  "smoke_events",
		},
		"summary": map[string]any{
			"columns": []map[string]any{
				{"column_name": "id", "column_type": "INTEGER", "count": "3", "approx_unique": "3", "null_percentage": "0", "min": "1", "max": "3"},
				{"column_name": "status", "column_type": "VARCHAR", "count": "3", "approx_unique": "2", "null_percentage": "0"},
				{"column_name": "latency_ms", "column_type": "INTEGER", "count": "3", "approx_unique": "3", "null_percentage": "0", "min": "10", "max": "30"},
			},
		},
	})
	genRes.AssertStatus(http.StatusOK)

	var genPayload struct {
		Spec duckengine.ContractSpec `json:"spec"`
		YAML string                  `json:"yaml"`
	}
	if err := json.Unmarshal([]byte(genRes.Body), &genPayload); err != nil {
		t.Fatalf("unmarshal contract generate: %v", err)
	}
	if genPayload.YAML == "" || genPayload.Spec.APIVersion != "v3.0.1" {
		t.Fatalf("unexpected generated contract: %+v", genPayload)
	}

	storeRes := authed.PostJSON(fmt.Sprintf("/workspaces/%d/contracts", ws.ID), map[string]any{
		"name":      "Smoke Events Contract",
		"yaml_spec": genPayload.YAML,
	})
	storeRes.AssertStatus(http.StatusCreated)

	var contract models.Contract
	if err := json.Unmarshal([]byte(storeRes.Body), &contract); err != nil {
		t.Fatalf("unmarshal contract: %v", err)
	}

	runRes := authed.PostJSON(fmt.Sprintf("/contracts/%d/run", contract.ID), nil)
	runRes.AssertStatus(http.StatusOK)

	var runPayload struct {
		Contract models.Contract              `json:"contract"`
		Result   duckengine.ContractRunResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(runRes.Body), &runPayload); err != nil {
		t.Fatalf("unmarshal contract run: %v", err)
	}
	if !runPayload.Result.Passed || runPayload.Contract.LastStatus != "passed" || runPayload.Result.RowCount != 3 {
		t.Fatalf("unexpected HTTP contract run result: %+v", runPayload)
	}

	// Part B: Git-native workspace CLI round-trip (RunQueryCLI + RunCheckCLI with --json).
	dir := t.TempDir()
	for _, sub := range []string{"queries", "contracts"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(rel, content string) string {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
		return full
	}

	mustWrite("ducklens.yaml", "version: 1\nname: smoke-ws\ndescription: Smoke CLI workspace\n")
	mustWrite("events.csv", "id,status,latency_ms\n1,ok,10\n2,ok,20\n3,warn,30\n")
	mustWrite("sources.yaml", "- name: events\n  path: events.csv\n  format: csv\n")
	queryPath := mustWrite("queries/ok_events.sql", "SELECT id, latency_ms FROM events WHERE status = 'ok' ORDER BY id\n")
	passContract := mustWrite("contracts/events_pass.yaml", `apiVersion: v3.0.1
kind: DataContract
name: Events Pass
dataset:
  target:
    kind: source
    name: events
rowCount:
  min: 1
schema:
  - name: id
    required: true
`)
	failContract := mustWrite("contracts/events_fail.yaml", `apiVersion: v3.0.1
kind: DataContract
name: Events Fail
dataset:
  target:
    kind: source
    name: events
rowCount:
  min: 100
schema:
  - name: id
    required: true
`)

	var stdout, stderr bytes.Buffer
	if code := commands.RunQueryCLI([]string{queryPath, "--workspace", dir, "--json"}, &stdout, &stderr); code != commands.ExitOK {
		t.Fatalf("RunQueryCLI exit=%d, want %d (stderr: %s)", code, commands.ExitOK, stderr.String())
	}
	var cliQueryRes duckengine.QueryResult
	if err := json.Unmarshal(stdout.Bytes(), &cliQueryRes); err != nil {
		t.Fatalf("unmarshal RunQueryCLI json: %v (out: %s)", err, stdout.String())
	}
	if cliQueryRes.RowCount != 2 {
		t.Fatalf("expected 2 ok events from RunQueryCLI, got %d", cliQueryRes.RowCount)
	}

	stdout.Reset()
	stderr.Reset()
	if code := commands.RunCheckCLI([]string{passContract, "--workspace", dir, "--json"}, &stdout, &stderr); code != commands.ExitOK {
		t.Fatalf("RunCheckCLI(pass) exit=%d, want %d (stderr: %s)", code, commands.ExitOK, stderr.String())
	}
	var passReport commands.CheckReport
	if err := json.Unmarshal(stdout.Bytes(), &passReport); err != nil {
		t.Fatalf("unmarshal RunCheckCLI(pass) json: %v (out: %s)", err, stdout.String())
	}
	if !passReport.Passed || passReport.Total != 1 || passReport.Failed != 0 {
		t.Fatalf("unexpected pass report: %+v", passReport)
	}

	stdout.Reset()
	stderr.Reset()
	if code := commands.RunCheckCLI([]string{failContract, "--workspace", dir, "--json"}, &stdout, &stderr); code != commands.ExitCheckFailed {
		t.Fatalf("RunCheckCLI(fail) exit=%d, want %d (stderr: %s)", code, commands.ExitCheckFailed, stderr.String())
	}
	var failReport commands.CheckReport
	if err := json.Unmarshal(stdout.Bytes(), &failReport); err != nil {
		t.Fatalf("unmarshal RunCheckCLI(fail) json: %v (out: %s)", err, stdout.String())
	}
	if failReport.Passed || failReport.Failed != 1 {
		t.Fatalf("unexpected fail report: %+v", failReport)
	}
}
