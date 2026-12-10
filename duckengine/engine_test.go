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
