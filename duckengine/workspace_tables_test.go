package duckengine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newLocalTestEngine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	backend, err := NewStorageBackend(StorageConfig{
		Mode:    StorageModeLocal,
		DataDir: dir,
	})
	if err != nil {
		t.Fatalf("NewStorageBackend: %v", err)
	}
	return NewWithOptions(Options{
		QueryTimeout: 15 * time.Second,
		Storage:      backend,
	})
}

func TestWorkspaceTables_MemoryModeReturnsEmpty(t *testing.T) {
	eng := New(10 * time.Second)
	tables, err := eng.ListWorkspaceTables(context.Background(), 42)
	if err != nil {
		t.Fatalf("ListWorkspaceTables in memory mode: %v", err)
	}
	if len(tables) != 0 {
		t.Fatalf("expected 0 tables in memory mode, got %d", len(tables))
	}
}

func TestWorkspaceTables_ListSampleSummarizeDrop(t *testing.T) {
	eng := newLocalTestEngine(t)
	ctx := context.Background()
	wsID := int64(7)

	// Write a CSV file to test that transient DataSource TEMP VIEWs are excluded from ListWorkspaceTables.
	csvPath := filepath.Join(t.TempDir(), "sales.csv")
	if err := os.WriteFile(csvPath, []byte("id,amount\n1,10.5\n2,20.0\n"), 0o644); err != nil {
		t.Fatalf("writing temp csv: %v", err)
	}

	sc := SessionContext{
		WorkspaceID: wsID,
		Sources: []SourceSpec{
			{Name: "raw_sales", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}

	// Create a persistent table and a persistent view inside the workspace catalog.
	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE orders (id INTEGER, customer VARCHAR, total DOUBLE); INSERT INTO orders VALUES (1, 'Ada', 99.5), (2, 'Grace', 140.0), (3, 'Linus', 50.0)`, sc, 100); err != nil {
		t.Fatalf("creating persistent table: %v", err)
	}
	if _, err := eng.ExecuteSQL(ctx, `CREATE VIEW high_value_orders AS SELECT id, customer, total FROM orders WHERE total >= 90`, sc, 100); err != nil {
		t.Fatalf("creating persistent view: %v", err)
	}
	if _, err := eng.ExecuteSQL(ctx, `CREATE SCHEMA analytics; CREATE TABLE analytics.daily_metrics (day DATE, hits BIGINT); INSERT INTO analytics.daily_metrics VALUES ('2026-12-01', 42)`, sc, 100); err != nil {
		t.Fatalf("creating custom schema table: %v", err)
	}

	tables, err := eng.ListWorkspaceTables(ctx, wsID)
	if err != nil {
		t.Fatalf("ListWorkspaceTables: %v", err)
	}
	if len(tables) != 3 {
		t.Fatalf("expected 3 persistent objects (2 tables + 1 view), got %d: %+v", len(tables), tables)
	}

	byKey := make(map[string]WorkspaceTableInfo, len(tables))
	for _, tbl := range tables {
		if tbl.Name == "raw_sales" {
			t.Fatalf("transient DataSource TEMP VIEW raw_sales should not appear in ListWorkspaceTables")
		}
		byKey[tbl.Schema+"."+tbl.Name] = tbl
	}

	orders, ok := byKey["main.orders"]
	if !ok {
		t.Fatalf("missing main.orders in %+v", tables)
	}
	if orders.Type != "TABLE" {
		t.Fatalf("expected orders.Type=TABLE, got %q", orders.Type)
	}
	if orders.RowCount == nil || *orders.RowCount != 3 {
		t.Fatalf("expected orders.RowCount=3, got %v", orders.RowCount)
	}
	if len(orders.Columns) != 3 || orders.Columns[0].Name != "id" || orders.Columns[1].Name != "customer" {
		t.Fatalf("unexpected orders columns: %+v", orders.Columns)
	}

	view, ok := byKey["main.high_value_orders"]
	if !ok {
		t.Fatalf("missing main.high_value_orders")
	}
	if view.Type != "VIEW" {
		t.Fatalf("expected view.Type=VIEW, got %q", view.Type)
	}
	if view.RowCount != nil {
		t.Fatalf("expected nil RowCount for view, got %d", *view.RowCount)
	}
	if len(view.Columns) != 3 {
		t.Fatalf("expected 3 columns on view, got %d", len(view.Columns))
	}

	// DescribeSources should include both DataSource and persistent workspace tables.
	schemaMap, err := eng.DescribeSources(ctx, sc)
	if err != nil {
		t.Fatalf("DescribeSources: %v", err)
	}
	if _, ok := schemaMap["raw_sales"]; !ok {
		t.Fatalf("expected raw_sales in DescribeSources")
	}
	if cols, ok := schemaMap["orders"]; !ok || len(cols) != 3 {
		t.Fatalf("expected orders with 3 cols in DescribeSources, got %v", cols)
	}
	if cols, ok := schemaMap["analytics.daily_metrics"]; !ok || len(cols) != 2 {
		t.Fatalf("expected analytics.daily_metrics in DescribeSources, got %v", cols)
	}

	// Sample table
	sampleRes, err := eng.SampleWorkspaceTable(ctx, wsID, "main", "orders", 2, 0)
	if err != nil {
		t.Fatalf("SampleWorkspaceTable: %v", err)
	}
	if sampleRes.RowCount != 2 {
		t.Fatalf("expected 2 sampled rows, got %d", sampleRes.RowCount)
	}

	// Summarize table
	sumRes, err := eng.SummarizeWorkspaceTable(ctx, wsID, "main", "orders", 100)
	if err != nil {
		t.Fatalf("SummarizeWorkspaceTable: %v", err)
	}
	if len(sumRes.Columns) != 3 {
		t.Fatalf("expected 3 summary columns, got %d", len(sumRes.Columns))
	}

	// Drop validation: wrong type should fail.
	if err := eng.DropWorkspaceTable(ctx, wsID, "main", "high_value_orders", "TABLE"); err == nil {
		t.Fatalf("expected error dropping VIEW as TABLE")
	}
	if err := eng.DropWorkspaceTable(ctx, wsID, "main", "orders", "DATABASE"); err == nil {
		t.Fatalf("expected error for invalid table type DATABASE")
	}

	// Drop view, then drop table.
	if err := eng.DropWorkspaceTable(ctx, wsID, "main", "high_value_orders", "VIEW"); err != nil {
		t.Fatalf("DropWorkspaceTable view: %v", err)
	}
	if err := eng.DropWorkspaceTable(ctx, wsID, "main", "orders", "TABLE"); err != nil {
		t.Fatalf("DropWorkspaceTable table: %v", err)
	}

	remaining, err := eng.ListWorkspaceTables(ctx, wsID)
	if err != nil {
		t.Fatalf("ListWorkspaceTables after drop: %v", err)
	}
	if len(remaining) != 1 || remaining[0].Name != "daily_metrics" {
		t.Fatalf("expected only analytics.daily_metrics remaining, got %+v", remaining)
	}
}
