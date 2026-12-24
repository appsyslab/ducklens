package duckengine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateReadOnlySQL(t *testing.T) {
	allowed := []string{
		"SELECT 1",
		"WITH cte AS (SELECT 1 AS x) SELECT * FROM cte",
		"DESCRIBE SELECT 1 AS a",
		"SHOW TABLES",
		"SUMMARIZE SELECT 1 AS a",
		"EXPLAIN SELECT 1",
		"  -- leading comment\nSELECT 42; ",
	}
	for _, q := range allowed {
		if err := ValidateReadOnlySQL(q); err != nil {
			t.Errorf("expected allowed SQL %q, got error: %v", q, err)
		}
	}

	blocked := []string{
		"",
		"DROP TABLE users",
		"DELETE FROM users WHERE id = 1",
		"INSERT INTO users VALUES (1)",
		"UPDATE users SET name = 'x'",
		"CREATE TABLE foo AS SELECT 1",
		"COPY (SELECT 1) TO '/tmp/out.csv'",
		"ATTACH '/tmp/other.duckdb'",
		"PRAGMA version",
		"INSTALL httpfs",
		"SELECT getenv('HOME')",
		"SELECT 1; DROP TABLE users",
	}
	for _, q := range blocked {
		if err := ValidateReadOnlySQL(q); err == nil {
			t.Errorf("expected blocked SQL %q, got nil error", q)
		}
	}
}

func TestAIToolsEndToEnd(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "orders.csv")
	if err := os.WriteFile(csvPath, []byte("region,revenue\nnorth,100\nsouth,250\nwest,150\n"), 0o600); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	eng := NewWithOptions(Options{QueryTimeout: 10 * time.Second})
	defer func() { _ = eng.Close() }()

	sc := SessionContext{
		UserID: 1,
		Sources: []SourceSpec{
			{Name: "orders", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}

	ctx := context.Background()

	// describe_sources returns schema without row data.
	descJSON, _, err := ExecuteAITool(ctx, eng, sc, "describe_sources", "{}", false)
	if err != nil {
		t.Fatalf("describe_sources failed: %v", err)
	}
	if !strings.Contains(descJSON, "orders") || !strings.Contains(descJSON, "revenue") {
		t.Fatalf("unexpected describe_sources output: %s", descJSON)
	}

	// run_sql with allowRowData=false withholds rows.
	noRowsJSON, _, err := ExecuteAITool(ctx, eng, sc, "run_sql", `{"sql":"SELECT region, revenue FROM orders ORDER BY region","max_rows":10}`, false)
	if err != nil {
		t.Fatalf("run_sql (no rows) failed: %v", err)
	}
	if strings.Contains(noRowsJSON, `"rows"`) {
		t.Fatalf("expected rows to be withheld when allowRowData=false, got: %s", noRowsJSON)
	}

	// run_sql with allowRowData=true returns bounded rows.
	withRowsJSON, _, err := ExecuteAITool(ctx, eng, sc, "run_sql", `{"sql":"SELECT region, revenue FROM orders ORDER BY region","max_rows":2}`, true)
	if err != nil {
		t.Fatalf("run_sql (with rows) failed: %v", err)
	}
	var parsed QueryResult
	if err := json.Unmarshal([]byte(withRowsJSON), &parsed); err != nil {
		t.Fatalf("unmarshal run_sql output: %v", err)
	}
	if parsed.RowCount != 2 || !parsed.Truncated {
		t.Fatalf("expected 2 truncated rows, got row_count=%d truncated=%v", parsed.RowCount, parsed.Truncated)
	}

	// run_sql rejects mutations.
	if _, _, err := ExecuteAITool(ctx, eng, sc, "run_sql", `{"sql":"DROP TABLE orders"}`, true); err == nil {
		t.Fatalf("expected mutation SQL to be rejected")
	}

	// create_chart produces ChartRenderer-compatible JSON.
	_, chart, err := ExecuteAITool(ctx, eng, sc, "create_chart", `{
		"title":"Revenue by Region",
		"chart_type":"bar",
		"x_column":"region",
		"y_column":"revenue",
		"sql":"SELECT region, revenue FROM orders ORDER BY region"
	}`, false)
	if err != nil {
		t.Fatalf("create_chart failed: %v", err)
	}
	if chart == nil || chart.ChartType != "bar" || !strings.Contains(chart.DataJSON, `"label":"north"`) {
		t.Fatalf("unexpected chart spec: %+v", chart)
	}

	// KPI chart format.
	_, kpiChart, err := ExecuteAITool(ctx, eng, sc, "create_chart", `{
		"title":"Total Revenue",
		"chart_type":"kpi",
		"y_column":"total",
		"sql":"SELECT SUM(revenue) AS total FROM orders"
	}`, false)
	if err != nil {
		t.Fatalf("create_chart kpi failed: %v", err)
	}
	if kpiChart == nil || !strings.Contains(kpiChart.DataJSON, `"mode":"kpi"`) || !strings.Contains(kpiChart.DataJSON, `"value":500`) {
		t.Fatalf("unexpected kpi chart spec: %+v", kpiChart)
	}
}
