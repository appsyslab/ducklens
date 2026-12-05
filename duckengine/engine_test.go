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
