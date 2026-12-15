package duckengine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/appsyslab/ducklens/telemetry"
)

func TestBuildCreateViewSQLFormats(t *testing.T) {
	cases := []struct {
		name string
		src  SourceSpec
		want string
	}{
		{
			name: "delta",
			src:  SourceSpec{Name: "orders", Path: "/data/orders_delta", Format: "delta"},
			want: `CREATE OR REPLACE TEMP VIEW "orders" AS SELECT * FROM delta_scan('/data/orders_delta')`,
		},
		{
			name: "iceberg",
			src:  SourceSpec{Name: "events", Path: "/data/events/metadata/v2.metadata.json", Format: "iceberg"},
			want: `CREATE OR REPLACE TEMP VIEW "events" AS SELECT * FROM iceberg_scan('/data/events/metadata/v2.metadata.json', allow_moved_paths = true)`,
		},
		{
			name: "parquet",
			src:  SourceSpec{Name: "sales", Path: "/data/sales.parquet", Format: "parquet"},
			want: `CREATE OR REPLACE TEMP VIEW "sales" AS SELECT * FROM read_parquet('/data/sales.parquet')`,
		},
		{
			name: "csv",
			src:  SourceSpec{Name: "raw", Path: "/data/raw.csv", Format: "csv"},
			want: `CREATE OR REPLACE TEMP VIEW "raw" AS SELECT * FROM read_csv('/data/raw.csv', auto_detect=true)`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildCreateViewSQL(tc.src)
			if got != tc.want {
				t.Fatalf("buildCreateViewSQL() =\n  %s\nwant:\n  %s", got, tc.want)
			}
		})
	}
}

func TestNeedsDeltaAndIcebergExtensions(t *testing.T) {
	plain := []SourceSpec{
		{Name: "a", Path: "/tmp/a.parquet", Format: "parquet"},
		{Name: "b", Path: "/tmp/b.csv", Format: "csv"},
	}
	if needsDelta(plain) {
		t.Fatalf("expected needsDelta=false for parquet/csv sources")
	}
	if needsIceberg(plain) {
		t.Fatalf("expected needsIceberg=false for parquet/csv sources")
	}

	withDelta := append(plain, SourceSpec{Name: "d", Path: "/tmp/d", Format: "delta"})
	if !needsDelta(withDelta) {
		t.Fatalf("expected needsDelta=true when delta source is present")
	}
	if needsIceberg(withDelta) {
		t.Fatalf("expected needsIceberg=false when only delta source is present")
	}

	withIceberg := append(plain, SourceSpec{Name: "i", Path: "/tmp/i", Format: "iceberg"})
	if !needsIceberg(withIceberg) {
		t.Fatalf("expected needsIceberg=true when iceberg source is present")
	}
}

func TestExecuteSQLDeltaLocalTable(t *testing.T) {
	eng := New(15 * time.Second)
	ctx := context.Background()

	// Create a valid minimal Delta Lake table using DuckDB to write the data parquet file.
	tableDir := t.TempDir()
	logDir := filepath.Join(tableDir, "_delta_log")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatalf("mkdir _delta_log: %v", err)
	}

	pqBytes, err := eng.ExportParquet(ctx, `SELECT 1::BIGINT AS id, 'alpha'::VARCHAR AS label UNION ALL SELECT 2::BIGINT, 'beta'::VARCHAR`, SessionContext{})
	if err != nil {
		t.Fatalf("generate parquet data file: %v", err)
	}
	dataFileName := "part-00000.parquet"
	dataFilePath := filepath.Join(tableDir, dataFileName)
	if err := os.WriteFile(dataFilePath, pqBytes, 0o644); err != nil {
		t.Fatalf("write parquet data file: %v", err)
	}

	schemaStr := `{"type":"struct","fields":[{"name":"id","type":"long","nullable":true,"metadata":{}},{"name":"label","type":"string","nullable":true,"metadata":{}}]}`
	commitLines := []map[string]any{
		{"protocol": map[string]any{"minReaderVersion": 1, "minWriterVersion": 2}},
		{"metaData": map[string]any{
			"id":               "test-delta-table",
			"format":           map[string]any{"provider": "parquet", "options": map[string]any{}},
			"schemaString":     schemaStr,
			"partitionColumns": []string{},
			"configuration":    map[string]any{},
			"createdTime":      1700000000000,
		}},
		{"add": map[string]any{
			"path":             dataFileName,
			"partitionValues":  map[string]any{},
			"size":             len(pqBytes),
			"modificationTime": 1700000000000,
			"dataChange":       true,
		}},
	}
	var commitBuf strings.Builder
	for _, line := range commitLines {
		b, err := json.Marshal(line)
		if err != nil {
			t.Fatalf("marshal delta commit line: %v", err)
		}
		commitBuf.Write(b)
		commitBuf.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(logDir, "00000000000000000000.json"), []byte(commitBuf.String()), 0o644); err != nil {
		t.Fatalf("write delta commit json: %v", err)
	}

	sc := SessionContext{
		Sources: []SourceSpec{{
			Name:       "delta_items",
			Path:       tableDir,
			SourceType: "local",
			Format:     "delta",
		}},
	}

	res, err := eng.ExecuteSQL(ctx, `SELECT id, label FROM "delta_items" ORDER BY id`, sc, 10)
	if err != nil {
		if strings.Contains(err.Error(), "loading DuckDB delta extension") ||
			strings.Contains(err.Error(), "Failed to download extension") ||
			strings.Contains(err.Error(), "HTTP Error") {
			t.Skipf("skipping live delta_scan check (delta extension unavailable offline): %v", err)
		}
		t.Fatalf("ExecuteSQL against delta table failed: %v", err)
	}
	if res.RowCount != 2 {
		t.Fatalf("expected 2 rows from delta table, got %d", res.RowCount)
	}
}

func TestExecuteSQLNestedTypesJSONSerialization(t *testing.T) {
	eng := New(15 * time.Second)
	ctx := context.Background()

	query := `
		SELECT
			{'id': 42, 'name': 'duck', 'created_at': TIMESTAMP '2026-01-15 10:30:00', 'meta': MAP {'env': 'prod', 'tier': '1'}} AS struct_col,
			[1, 2, 3] AS list_col,
			MAP {1: 'one', 2: 'two'} AS int_map_col,
			MAP {'a': [10, 20], 'b': [30]} AS nested_map_col,
			'{"hello":"world","nums":[1,2]}'::JSON AS json_col,
			NULL::STRUCT(x INT) AS null_struct
	`

	res, err := eng.ExecuteSQL(ctx, query, SessionContext{}, 10)
	if err != nil {
		t.Fatalf("ExecuteSQL with nested types failed: %v", err)
	}
	if res.RowCount != 1 {
		t.Fatalf("expected 1 row, got %d", res.RowCount)
	}
	if len(res.Columns) != 6 {
		t.Fatalf("expected 6 columns, got %d", len(res.Columns))
	}

	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal(QueryResult) failed for nested types: %v", err)
	}

	var decoded struct {
		Columns  []ColumnInfo `json:"columns"`
		Rows     [][]any      `json:"rows"`
		RowCount int          `json:"row_count"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if decoded.RowCount != 1 || len(decoded.Rows) != 1 {
		t.Fatalf("unexpected decoded row count: %d", decoded.RowCount)
	}

	row := decoded.Rows[0]

	structVal, ok := row[0].(map[string]any)
	if !ok {
		t.Fatalf("expected struct_col to decode as object, got %T (%v)", row[0], row[0])
	}
	if structVal["name"] != "duck" {
		t.Fatalf("expected struct_col.name='duck', got %v", structVal["name"])
	}
	if _, ok := structVal["meta"].(map[string]any); !ok {
		t.Fatalf("expected struct_col.meta to decode as object, got %T", structVal["meta"])
	}

	listVal, ok := row[1].([]any)
	if !ok || len(listVal) != 3 {
		t.Fatalf("expected list_col to decode as 3-element array, got %T (%v)", row[1], row[1])
	}

	intMapVal, ok := row[2].(map[string]any)
	if !ok {
		t.Fatalf("expected int_map_col to decode as object with string keys, got %T (%v)", row[2], row[2])
	}
	if intMapVal["1"] != "one" || intMapVal["2"] != "two" {
		t.Fatalf("unexpected int_map_col contents: %v", intMapVal)
	}

	nestedMapVal, ok := row[3].(map[string]any)
	if !ok {
		t.Fatalf("expected nested_map_col to decode as object, got %T (%v)", row[3], row[3])
	}
	if aList, ok := nestedMapVal["a"].([]any); !ok || len(aList) != 2 {
		t.Fatalf("expected nested_map_col['a'] to be 2-element array, got %T (%v)", nestedMapVal["a"], nestedMapVal["a"])
	}

	if row[4] == nil {
		t.Fatalf("expected json_col to be non-nil")
	}

	if row[5] != nil {
		t.Fatalf("expected null_struct to be nil, got %v", row[5])
	}
}

func TestExecuteSQLMaxRowsLimitAndTruncation(t *testing.T) {
	eng := New(30 * time.Second)
	ctx := context.Background()

	cases := []struct {
		name          string
		query         string
		maxRows       int
		wantCount     int
		wantTruncated bool
	}{
		{
			name:          "default_when_zero",
			query:         `SELECT i FROM range(1200) t(i)`,
			maxRows:       0,
			wantCount:     1000,
			wantTruncated: true,
		},
		{
			name:          "default_when_above_100k",
			query:         `SELECT i FROM range(1200) t(i)`,
			maxRows:       100001,
			wantCount:     1000,
			wantTruncated: true,
		},
		{
			name:          "exact_without_truncation",
			query:         `SELECT i FROM range(25) t(i)`,
			maxRows:       25,
			wantCount:     25,
			wantTruncated: false,
		},
		{
			name:          "ten_thousand_truncated",
			query:         `SELECT i FROM range(10050) t(i)`,
			maxRows:       10000,
			wantCount:     10000,
			wantTruncated: true,
		},
		{
			name:          "hundred_thousand_truncated",
			query:         `SELECT i FROM range(100005) t(i)`,
			maxRows:       100000,
			wantCount:     100000,
			wantTruncated: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := eng.ExecuteSQL(ctx, tc.query, SessionContext{}, tc.maxRows)
			if err != nil {
				t.Fatalf("ExecuteSQL failed: %v", err)
			}
			if res.RowCount != tc.wantCount {
				t.Fatalf("RowCount = %d, want %d", res.RowCount, tc.wantCount)
			}
			if res.Truncated != tc.wantTruncated {
				t.Fatalf("Truncated = %v, want %v", res.Truncated, tc.wantTruncated)
			}
		})
	}
}

func TestParseDuckDBProfileJSONAndPercentages(t *testing.T) {
	sampleJSON := `{
		"query_name": "SELECT region, SUM(amount) FROM sales GROUP BY region",
		"latency": 0.100,
		"rows_returned": 2,
		"children": [
			{
				"operator_name": "HASH_GROUP_BY",
				"operator_type": "HASH_GROUP_BY",
				"operator_timing": 0.060,
				"operator_cardinality": 2,
				"extra_info": {
					"Groups": "#0",
					"Aggregates": "sum(#1)"
				},
				"children": [
					{
						"operator_name": "SEQ_SCAN",
						"operator_type": "TABLE_SCAN",
						"operator_timing": 0.040,
						"operator_cardinality": 1000,
						"operator_rows_scanned": 1000,
						"extra_info": {
							"Table": "sales",
							"Filters": "amount > 0"
						},
						"children": []
					}
				]
			}
		]
	}`

	prof, err := ParseDuckDBProfileJSON([]byte(sampleJSON))
	if err != nil {
		t.Fatalf("ParseDuckDBProfileJSON failed: %v", err)
	}
	if prof.OperatorCount != 2 {
		t.Fatalf("OperatorCount = %d, want 2", prof.OperatorCount)
	}
	if prof.TotalTimeMs != 100 {
		t.Fatalf("TotalTimeMs = %v, want 100", prof.TotalTimeMs)
	}
	if prof.Root == nil || prof.Root.OperatorName != "HASH_GROUP_BY" {
		t.Fatalf("unexpected root node: %+v", prof.Root)
	}
	if prof.Root.SelfTimeMs != 60 || prof.Root.WallTimeMs != 100 || prof.Root.PctOfTotal != 60 {
		t.Fatalf("unexpected root timings: self=%v wall=%v pct=%v", prof.Root.SelfTimeMs, prof.Root.WallTimeMs, prof.Root.PctOfTotal)
	}
	if len(prof.Root.Children) != 1 || prof.Root.Children[0].SelfTimeMs != 40 || prof.Root.Children[0].PctOfTotal != 40 {
		t.Fatalf("unexpected child timings: %+v", prof.Root.Children)
	}
	if len(prof.Bottlenecks) != 2 || prof.Bottlenecks[0].OperatorName != "HASH_GROUP_BY" || prof.Bottlenecks[1].OperatorName != "SEQ_SCAN" {
		t.Fatalf("unexpected bottlenecks ordering: %+v", prof.Bottlenecks)
	}
	if !strings.Contains(prof.Bottlenecks[1].ExtraSummary, "Table: sales") {
		t.Fatalf("expected ExtraSummary to contain Table: sales, got %q", prof.Bottlenecks[1].ExtraSummary)
	}
}

func TestExecuteSQLWithOptionsProfileAndDDLFallback(t *testing.T) {
	eng := New(15 * time.Second)
	ctx := context.Background()

	// 1. Profile disabled: Profile must be nil.
	noProf, err := eng.ExecuteSQLWithOptions(ctx, `SELECT i, i * 2 AS doubled FROM range(50) t(i)`, SessionContext{}, ExecuteSQLOptions{
		MaxRows: 100,
		Profile: false,
	})
	if err != nil {
		t.Fatalf("ExecuteSQLWithOptions(profile=false) failed: %v", err)
	}
	if noProf.Profile != nil {
		t.Fatalf("expected nil profile when Profile=false, got %+v", noProf.Profile)
	}

	// 2. Profile enabled on an analytical query: returns rows AND parsed profile DAG.
	withProf, err := eng.ExecuteSQLWithOptions(
		ctx,
		`SELECT (i % 5) AS grp, COUNT(*) AS cnt, SUM(i) AS total FROM range(500) t(i) GROUP BY grp ORDER BY grp`,
		SessionContext{},
		ExecuteSQLOptions{MaxRows: 100, Profile: true},
	)
	if err != nil {
		t.Fatalf("ExecuteSQLWithOptions(profile=true) failed: %v", err)
	}
	if withProf.RowCount != 5 {
		t.Fatalf("RowCount = %d, want 5", withProf.RowCount)
	}
	if withProf.Profile == nil {
		t.Fatalf("expected non-nil QueryProfile when Profile=true")
	}
	if withProf.Profile.Root == nil || withProf.Profile.OperatorCount == 0 || len(withProf.Profile.Bottlenecks) == 0 {
		t.Fatalf("expected populated profile DAG and bottlenecks, got %+v", withProf.Profile)
	}

	// 3. DDL / pragma statement with Profile=true must succeed gracefully.
	ddlRes, err := eng.ExecuteSQLWithOptions(
		ctx,
		`CREATE TEMP TABLE _prof_ddl_check (id INT, label VARCHAR)`,
		SessionContext{},
		ExecuteSQLOptions{MaxRows: 10, Profile: true},
	)
	if err != nil {
		t.Fatalf("DDL with Profile=true should not fail: %v", err)
	}
	if ddlRes == nil {
		t.Fatalf("expected non-nil QueryResult for DDL")
	}
}

func TestSummarizeSQLEnrichedHistogramAndTopValues(t *testing.T) {
	eng := New(15 * time.Second)
	ctx := context.Background()

	query := `
		SELECT
			i::INTEGER AS score,
			CASE WHEN i % 3 = 0 THEN 'alpha' WHEN i % 3 = 1 THEN 'beta' ELSE 'gamma' END AS category,
			{'k': i} AS nested_obj
		FROM range(60) t(i)
	`

	sum, err := eng.SummarizeSQL(ctx, query, SessionContext{}, 100)
	if err != nil {
		t.Fatalf("SummarizeSQL failed: %v", err)
	}
	if len(sum.Columns) != 3 {
		t.Fatalf("expected 3 summary columns, got %d", len(sum.Columns))
	}

	byName := make(map[string]SummaryColumn, len(sum.Columns))
	for _, c := range sum.Columns {
		byName[c.ColumnName] = c
	}

	scoreCol := byName["score"]
	if len(scoreCol.Histogram) != summarizeHistogramBins {
		t.Fatalf("expected %d histogram bins for numeric column score, got %d", summarizeHistogramBins, len(scoreCol.Histogram))
	}
	var binSum int64
	for _, b := range scoreCol.Histogram {
		binSum += b.Count
	}
	if binSum != 60 {
		t.Fatalf("expected histogram bin counts to sum to 60, got %d", binSum)
	}

	catCol := byName["category"]
	if len(catCol.TopValues) != 3 {
		t.Fatalf("expected 3 top_values for category, got %d (%+v)", len(catCol.TopValues), catCol.TopValues)
	}
	if catCol.TopValues[0].Count != 20 {
		t.Fatalf("expected top category count 20, got %d", catCol.TopValues[0].Count)
	}

	nestedCol := byName["nested_obj"]
	if len(nestedCol.Histogram) != 0 || len(nestedCol.TopValues) != 0 {
		t.Fatalf("expected nested column to skip histogram/top_values, got hist=%d top=%d", len(nestedCol.Histogram), len(nestedCol.TopValues))
	}
}

func TestOpenSessionSourceWarningsAndTelemetry(t *testing.T) {
	tmpDir := t.TempDir()
	validCSV := filepath.Join(tmpDir, "valid.csv")
	if err := os.WriteFile(validCSV, []byte("id,label\n1,alpha\n2,beta\n"), 0o644); err != nil {
		t.Fatalf("writing valid csv: %v", err)
	}
	missingCSV := filepath.Join(tmpDir, "deleted.csv")
	missingDuckDB := filepath.Join(tmpDir, "missing_dir", "missing.duckdb")

	rec := telemetry.NewRecorder("ducklens-test", "testing", 250)
	eng := NewWithOptions(Options{
		QueryTimeout: 15 * time.Second,
		Telemetry:    rec,
	})
	ctx := context.Background()

	sc := SessionContext{
		Sources: []SourceSpec{
			{Name: "valid_sales", Path: validCSV, SourceType: "local", Format: "csv"},
			{Name: "bad-ident", Path: validCSV, SourceType: "local", Format: "csv"},
			{Name: "ws", Path: validCSV, SourceType: "local", Format: "csv"},
			{Name: "deleted_csv", Path: missingCSV, SourceType: "local", Format: "csv"},
			{Name: "broken_db", Path: missingDuckDB, SourceType: "local", Format: "duckdb"},
		},
	}

	// 1. ExecuteSQL should succeed against the valid source and surface all 4 warnings.
	res, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) AS cnt FROM valid_sales`, sc, 100)
	if err != nil {
		t.Fatalf("ExecuteSQL failed: %v", err)
	}
	if res.RowCount != 1 {
		t.Fatalf("expected 1 row, got %d", res.RowCount)
	}
	if len(res.SourceWarnings) != 4 {
		t.Fatalf("expected 4 source warnings from ExecuteSQL, got %d: %+v", len(res.SourceWarnings), res.SourceWarnings)
	}

	warnByName := make(map[string]string, len(res.SourceWarnings))
	for _, w := range res.SourceWarnings {
		warnByName[w.Name] = w.Error
	}
	if !strings.Contains(warnByName["bad-ident"], "invalid source identifier") {
		t.Fatalf("expected invalid identifier warning for bad-ident, got %q", warnByName["bad-ident"])
	}
	if !strings.Contains(warnByName["ws"], "reserved") {
		t.Fatalf("expected reserved name warning for ws, got %q", warnByName["ws"])
	}
	if warnByName["deleted_csv"] == "" {
		t.Fatalf("expected non-empty error warning for deleted_csv")
	}
	if warnByName["broken_db"] == "" {
		t.Fatalf("expected non-empty error warning for broken_db")
	}

	// Verify telemetry recorded the 4 source_warning events.
	snap := rec.Snapshot(0)
	var warningEvents []telemetry.TelemetryEvent
	for _, ev := range snap.Events {
		if ev.Kind == "source_warning" {
			warningEvents = append(warningEvents, ev)
		}
	}
	if len(warningEvents) != 4 {
		t.Fatalf("expected 4 source_warning telemetry events, got %d (%+v)", len(warningEvents), warningEvents)
	}
	for _, ev := range warningEvents {
		if ev.Severity != "warn" {
			t.Fatalf("expected severity=warn, got %q", ev.Severity)
		}
		if ev.Attributes["source"] == "" || ev.Attributes["error"] == "" {
			t.Fatalf("expected source and error attributes, got %+v", ev.Attributes)
		}
	}

	// 2. SummarizeSource should also succeed against the valid source and surface all 4 warnings.
	sum, err := eng.SummarizeSource(ctx, "valid_sales", sc, 100)
	if err != nil {
		t.Fatalf("SummarizeSource failed: %v", err)
	}
	if len(sum.Columns) != 2 {
		t.Fatalf("expected 2 summarized columns, got %d", len(sum.Columns))
	}
	if len(sum.SourceWarnings) != 4 {
		t.Fatalf("expected 4 source warnings from SummarizeSource, got %d: %+v", len(sum.SourceWarnings), sum.SourceWarnings)
	}
}
