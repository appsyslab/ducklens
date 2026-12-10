package feature_test

import (
	"encoding/json"
	"testing"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/tests"
)

func TestExecuteQueryWithProfileAndEnrichedSummarize(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 1. POST /queries/execute with profile: true returns parsed execution profile.
	execRes := authed.PostJSON("/queries/execute", map[string]any{
		"sql":     `SELECT (i % 4) AS bucket, COUNT(*) AS cnt, SUM(i) AS total FROM range(200) t(i) GROUP BY bucket ORDER BY bucket`,
		"profile": true,
	}).AssertOK()

	var execPayload struct {
		Result duckengine.QueryResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(execRes.Body), &execPayload); err != nil {
		t.Fatalf("decode profiled execute response: %v", err)
	}
	if execPayload.Result.RowCount != 4 {
		t.Fatalf("RowCount = %d, want 4", execPayload.Result.RowCount)
	}
	if execPayload.Result.Profile == nil {
		t.Fatalf("expected non-nil result.profile when profile=true")
	}
	if execPayload.Result.Profile.OperatorCount == 0 || execPayload.Result.Profile.Root == nil {
		t.Fatalf("expected populated profile DAG, got %+v", execPayload.Result.Profile)
	}
	if len(execPayload.Result.Profile.Bottlenecks) == 0 {
		t.Fatalf("expected non-empty bottlenecks in profile")
	}

	// 2. POST /queries/execute with profile: false omits result.profile.
	plainRes := authed.PostJSON("/queries/execute", map[string]any{
		"sql":     `SELECT 1 AS ok`,
		"profile": false,
	}).AssertOK()

	var plainPayload struct {
		Result duckengine.QueryResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(plainRes.Body), &plainPayload); err != nil {
		t.Fatalf("decode plain execute response: %v", err)
	}
	if plainPayload.Result.Profile != nil {
		t.Fatalf("expected nil result.profile when profile=false, got %+v", plainPayload.Result.Profile)
	}

	// 3. POST /queries/summarize returns histogram for numeric columns and top_values for text columns.
	sumRes := authed.PostJSON("/queries/summarize", map[string]any{
		"sql": `SELECT i::INTEGER AS amount, CASE WHEN i % 2 = 0 THEN 'US' ELSE 'EU' END AS region FROM range(40) t(i)`,
	}).AssertOK()

	var sumPayload duckengine.SummaryResult
	if err := json.Unmarshal([]byte(sumRes.Body), &sumPayload); err != nil {
		t.Fatalf("decode summarize response: %v", err)
	}
	if len(sumPayload.Columns) != 2 {
		t.Fatalf("expected 2 summarized columns, got %d", len(sumPayload.Columns))
	}

	var amountCol, regionCol *duckengine.SummaryColumn
	for i := range sumPayload.Columns {
		switch sumPayload.Columns[i].ColumnName {
		case "amount":
			amountCol = &sumPayload.Columns[i]
		case "region":
			regionCol = &sumPayload.Columns[i]
		}
	}
	if amountCol == nil || len(amountCol.Histogram) == 0 {
		t.Fatalf("expected numeric column 'amount' to include histogram bins, got %+v", amountCol)
	}
	if regionCol == nil || len(regionCol.TopValues) != 2 {
		t.Fatalf("expected text column 'region' to include 2 top_values, got %+v", regionCol)
	}
}
