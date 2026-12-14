package duckengine

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDetectLocalFormat_ExpandedFormatsAndIcebergPrecedence(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		filename string
		wantFmt  string
	}{
		{"events.json", "json"},
		{"events.jsonl", "json"},
		{"events.ndjson", "json"},
		{"events.json.gz", "json"},
		{"report.xlsx", "xlsx"},
		{"warehouse.duckdb", "duckdb"},
		{"legacy.db", "duckdb"},
		{"app.sqlite", "sqlite"},
		{"app.sqlite3", "sqlite"},
		{"v1.metadata.json", "iceberg"},
		{"00002-abc.metadata.json", "iceberg"},
	}

	for _, tc := range cases {
		p := filepath.Join(dir, tc.filename)
		if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", tc.filename, err)
		}
		gotFmt, _, err := DetectLocalFormat(p)
		if err != nil {
			t.Fatalf("DetectLocalFormat(%s) unexpected error: %v", tc.filename, err)
		}
		if gotFmt != tc.wantFmt {
			t.Fatalf("DetectLocalFormat(%s) = %q, want %q", tc.filename, gotFmt, tc.wantFmt)
		}
	}

	// Directory containing NDJSON files should resolve to json glob.
	jsonDir := filepath.Join(dir, "ndjson_dir")
	if err := os.MkdirAll(jsonDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(jsonDir, "part1.jsonl"), []byte(`{"id":1}`+"\n"), 0o644); err != nil {
		t.Fatalf("write jsonl: %v", err)
	}
	gotFmt, gotPath, err := DetectLocalFormat(jsonDir)
	if err != nil {
		t.Fatalf("DetectLocalFormat(jsonDir) error: %v", err)
	}
	if gotFmt != "json" || !strings.HasSuffix(gotPath, "*.jsonl") {
		t.Fatalf("DetectLocalFormat(jsonDir) = (%q, %q), want (json, *.jsonl)", gotFmt, gotPath)
	}
}

func TestJSONSourceQuerying(t *testing.T) {
	dir := t.TempDir()
	ndjsonPath := filepath.Join(dir, "orders.ndjson")
	content := "{\"id\":1,\"region\":\"east\",\"amount\":120.5}\n{\"id\":2,\"region\":\"west\",\"amount\":250.0}\n"
	if err := os.WriteFile(ndjsonPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write ndjson: %v", err)
	}

	eng := New(15 * time.Second)
	sc := SessionContext{
		Sources: []SourceSpec{
			{
				Name:       "orders_json",
				Path:       ndjsonPath,
				SourceType: "local",
				Format:     "json",
				Options:    SourceOptions{JSONFormat: "newline_delimited"},
			},
		},
	}

	res, err := eng.ExecuteSQL(context.Background(), `SELECT region, SUM(amount) AS total FROM "orders_json" GROUP BY region ORDER BY region`, sc, 100)
	if err != nil {
		t.Fatalf("ExecuteSQL json error: %v", err)
	}
	if res.RowCount != 2 {
		t.Fatalf("expected 2 rows, got %d", res.RowCount)
	}
}

func TestAttachedDuckDB_ReadOnlyReadWriteAndCatalogHelpers(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "sample.duckdb")

	// Seed a standalone DuckDB file with a table and a view.
	seedDB, err := sql.Open("duckdb", dbPath)
	if err != nil {
		t.Fatalf("open seed duckdb: %v", err)
	}
	if _, err := seedDB.Exec(`
		CREATE TABLE products (id INTEGER, name VARCHAR, price DOUBLE);
		INSERT INTO products VALUES (1, 'Widget', 19.5), (2, 'Gadget', 42.0);
		CREATE VIEW expensive_products AS SELECT * FROM products WHERE price > 20;
	`); err != nil {
		_ = seedDB.Close()
		t.Fatalf("seed duckdb: %v", err)
	}
	_ = seedDB.Close()

	eng := New(15 * time.Second)
	ctx := context.Background()

	// 1. Reserved alias "ws" must be rejected.
	wsSrc := SourceSpec{Name: "ws", Path: dbPath, SourceType: "local", Format: "duckdb"}
	if _, err := eng.ListAttachedDBTables(ctx, wsSrc); err == nil {
		t.Fatalf("expected reserved alias 'ws' to be rejected")
	}

	// 2. Default (ReadOnly == nil -> read-only) attaches cleanly and lists tables + views.
	roSrc := SourceSpec{Name: "ext_db", Path: dbPath, SourceType: "local", Format: "duckdb"}
	tables, err := eng.ListAttachedDBTables(ctx, roSrc)
	if err != nil {
		t.Fatalf("ListAttachedDBTables error: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 objects (products + expensive_products), got %d: %+v", len(tables), tables)
	}

	// 3. Sample & Summarize attached table.
	sampleRes, err := eng.SampleAttachedDBTable(ctx, roSrc, "main", "products", 10, 0)
	if err != nil {
		t.Fatalf("SampleAttachedDBTable error: %v", err)
	}
	if sampleRes.RowCount != 2 {
		t.Fatalf("expected 2 sampled rows, got %d", sampleRes.RowCount)
	}

	sumRes, err := eng.SummarizeAttachedDBTable(ctx, roSrc, "main", "products", 100)
	if err != nil {
		t.Fatalf("SummarizeAttachedDBTable error: %v", err)
	}
	if len(sumRes.Columns) != 3 {
		t.Fatalf("expected 3 summarized columns, got %d", len(sumRes.Columns))
	}

	// 4. DescribeSources includes attached DB tables for autocomplete.
	schemaMap, err := eng.DescribeSources(ctx, SessionContext{Sources: []SourceSpec{roSrc}})
	if err != nil {
		t.Fatalf("DescribeSources error: %v", err)
	}
	if cols, ok := schemaMap["ext_db.products"]; !ok || len(cols) != 3 {
		t.Fatalf("expected ext_db.products with 3 columns in schemaMap, got %+v", schemaMap)
	}

	// 5. Read-only attach must reject write statements.
	if _, err := eng.ExecuteSQL(ctx, `INSERT INTO ext_db.products VALUES (3, 'Blocked', 99.0)`, SessionContext{Sources: []SourceSpec{roSrc}}, 10); err == nil {
		t.Fatalf("expected write into READ_ONLY attached duckdb to fail")
	}

	// 6. Explicit ReadOnly: false allows write statements.
	rwFlag := false
	rwSrc := SourceSpec{
		Name:       "ext_db",
		Path:       dbPath,
		SourceType: "local",
		Format:     "duckdb",
		Options:    SourceOptions{ReadOnly: &rwFlag},
	}
	if _, err := eng.ExecuteSQL(ctx, `INSERT INTO ext_db.products VALUES (3, 'Allowed', 99.0)`, SessionContext{Sources: []SourceSpec{rwSrc}}, 10); err != nil {
		t.Fatalf("expected write into read-write attached duckdb to succeed, got: %v", err)
	}

	verifyRes, err := eng.SampleAttachedDBTable(ctx, roSrc, "main", "products", 10, 0)
	if err != nil {
		t.Fatalf("verify sample after write: %v", err)
	}
	if verifyRes.RowCount != 3 {
		t.Fatalf("expected 3 rows after read-write insert, got %d", verifyRes.RowCount)
	}
}

func TestBuildAttachDBSQL(t *testing.T) {
	rw := false
	ro := true

	gotDuckRO := buildAttachDBSQL(SourceSpec{Name: "a", Path: "/tmp/x.duckdb", Format: "duckdb"})
	if gotDuckRO != `ATTACH '/tmp/x.duckdb' AS "a" (READ_ONLY)` {
		t.Fatalf("unexpected default duckdb attach SQL: %s", gotDuckRO)
	}

	gotDuckRW := buildAttachDBSQL(SourceSpec{Name: "a", Path: "/tmp/x.duckdb", Format: "duckdb", Options: SourceOptions{ReadOnly: &rw}})
	if gotDuckRW != `ATTACH '/tmp/x.duckdb' AS "a"` {
		t.Fatalf("unexpected rw duckdb attach SQL: %s", gotDuckRW)
	}

	gotSQLiteRO := buildAttachDBSQL(SourceSpec{Name: "s", Path: "/tmp/x.sqlite", Format: "sqlite", Options: SourceOptions{ReadOnly: &ro}})
	if gotSQLiteRO != `ATTACH '/tmp/x.sqlite' AS "s" (TYPE SQLITE, READ_ONLY)` {
		t.Fatalf("unexpected ro sqlite attach SQL: %s", gotSQLiteRO)
	}

	gotSQLiteRW := buildAttachDBSQL(SourceSpec{Name: "s", Path: "/tmp/x.sqlite", Format: "sqlite", Options: SourceOptions{ReadOnly: &rw}})
	if gotSQLiteRW != `ATTACH '/tmp/x.sqlite' AS "s" (TYPE SQLITE)` {
		t.Fatalf("unexpected rw sqlite attach SQL: %s", gotSQLiteRW)
	}
}
