package duckengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunDataDiff_SchemaAndRowDiff(t *testing.T) {
	eng := New(10 * time.Second)

	res, err := eng.RunDataDiff(context.Background(), SessionContext{}, DiffRequest{
		Left: DiffTarget{
			Kind: "sql",
			SQL: `
				SELECT * FROM (VALUES
					(1, 'alice', 100::INTEGER, 'old_only_val'),
					(2, 'bob', 200::INTEGER, 'same'),
					(3, 'carol', 300::INTEGER, 'left_only')
				) AS t(id, name, amount, legacy_col)
			`,
		},
		Right: DiffTarget{
			Kind: "sql",
			SQL: `
				SELECT * FROM (VALUES
					(1, 'alice', 150.5::DOUBLE, 'extra_1'),
					(2, 'bob', 200.0::DOUBLE, 'extra_2'),
					(4, 'dave', 400.0::DOUBLE, 'extra_4')
				) AS t(id, name, amount, new_col)
			`,
		},
		KeyColumns: []string{"id"},
		SamplePct:  100,
	})
	if err != nil {
		t.Fatalf("RunDataDiff failed: %v", err)
	}

	if res.TotalLeftRows != 3 || res.TotalRightRows != 3 {
		t.Fatalf("unexpected totals: left=%d right=%d", res.TotalLeftRows, res.TotalRightRows)
	}
	if res.LeftOnlyCount != 1 || res.RightOnlyCount != 1 {
		t.Fatalf("unexpected left/right only counts: left_only=%d right_only=%d", res.LeftOnlyCount, res.RightOnlyCount)
	}
	if res.ChangedRowCount != 1 || res.UnchangedRowCount != 1 {
		t.Fatalf("unexpected changed/unchanged counts: changed=%d unchanged=%d", res.ChangedRowCount, res.UnchangedRowCount)
	}
	if res.SamplePct != 100 {
		t.Fatalf("expected SamplePct=100, got %d", res.SamplePct)
	}

	// Schema diff: amount type_changed (INTEGER -> DOUBLE), legacy_col removed, new_col added.
	changeMap := make(map[string]DiffSchemaChange, len(res.SchemaChanges))
	for _, sc := range res.SchemaChanges {
		changeMap[sc.Column] = sc
	}
	if c, ok := changeMap["legacy_col"]; !ok || c.ChangeType != "removed" {
		t.Fatalf("expected legacy_col removed, got %+v", c)
	}
	if c, ok := changeMap["new_col"]; !ok || c.ChangeType != "added" {
		t.Fatalf("expected new_col added, got %+v", c)
	}
	if c, ok := changeMap["amount"]; !ok || c.ChangeType != "type_changed" {
		t.Fatalf("expected amount type_changed, got %+v", c)
	}

	// Column stats: name (0 changed), amount (1 changed, 50%).
	statMap := make(map[string]DiffColumnStat, len(res.ColumnStats))
	for _, st := range res.ColumnStats {
		statMap[st.Column] = st
	}
	if st := statMap["name"]; st.ChangedRows != 0 {
		t.Fatalf("expected name ChangedRows=0, got %+v", st)
	}
	if st := statMap["amount"]; st.ChangedRows != 1 || len(st.Samples) != 1 {
		t.Fatalf("expected amount ChangedRows=1 with 1 sample, got %+v", st)
	}

	// ChangedRows includes 1 changed + 1 left_only + 1 right_only = 3 rows.
	if len(res.ChangedRows) != 3 {
		t.Fatalf("expected 3 drill-down rows, got %d", len(res.ChangedRows))
	}
	if len(res.ChangedRowsColumns) == 0 || res.ChangedRowsColumns[0].Name != "_diff_status" {
		t.Fatalf("expected _diff_status first column, got %+v", res.ChangedRowsColumns)
	}
}

func TestRunDataDiff_CompositeKeys(t *testing.T) {
	eng := New(10 * time.Second)

	res, err := eng.RunDataDiff(context.Background(), SessionContext{}, DiffRequest{
		Left: DiffTarget{
			Kind: "sql",
			SQL:  `SELECT * FROM (VALUES ('us', 1, 'a'), ('eu', 1, 'b')) AS t(region, id, val)`,
		},
		Right: DiffTarget{
			Kind: "sql",
			SQL:  `SELECT * FROM (VALUES ('us', 1, 'a'), ('eu', 1, 'c')) AS t(region, id, val)`,
		},
		KeyColumns: []string{"region", "id"},
	})
	if err != nil {
		t.Fatalf("RunDataDiff composite keys failed: %v", err)
	}
	if res.UnchangedRowCount != 1 || res.ChangedRowCount != 1 {
		t.Fatalf("expected 1 unchanged and 1 changed, got unchanged=%d changed=%d", res.UnchangedRowCount, res.ChangedRowCount)
	}
	if len(res.ColumnStats) != 1 || len(res.ColumnStats[0].Samples) != 1 || res.ColumnStats[0].Samples[0].Key != "eu | 1" {
		t.Fatalf("expected composite sample key 'eu | 1', got %+v", res.ColumnStats)
	}
}

func TestRunDataDiff_SourceAndWorkspaceTableAndSampled(t *testing.T) {
	csvPath := filepath.Join(t.TempDir(), "left.csv")
	f, err := os.Create(csvPath)
	if err != nil {
		t.Fatalf("create csv: %v", err)
	}
	_, _ = f.WriteString("id,val\n")
	for i := 1; i <= 200; i++ {
		_, _ = fmt.Fprintf(f, "%d,v%d\n", i, i)
	}
	_ = f.Close()

	eng := newLocalTestEngine(t)

	sc := SessionContext{
		WorkspaceID: 42,
		Sources: []SourceSpec{
			{Name: "left_src", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}

	// Create a persistent workspace table with 1 modified row.
	_, err = eng.ExecuteSQL(context.Background(), `CREATE OR REPLACE TABLE main.ws_right AS SELECT i AS id, CASE WHEN i = 5 THEN 'changed' ELSE 'v' || i::VARCHAR END AS val FROM range(1, 201) t(i)`, sc, 10)
	if err != nil {
		t.Fatalf("create workspace table failed: %v", err)
	}

	// Full scan diff between registered source and workspace_table.
	res, err := eng.RunDataDiff(context.Background(), sc, DiffRequest{
		Left:       DiffTarget{Kind: "source", Name: "left_src"},
		Right:      DiffTarget{Kind: "workspace_table", Schema: "main", Table: "ws_right"},
		KeyColumns: []string{"id"},
		SamplePct:  100,
	})
	if err != nil {
		t.Fatalf("RunDataDiff source vs workspace_table failed: %v", err)
	}
	if res.TotalLeftRows != 200 || res.TotalRightRows != 200 {
		t.Fatalf("expected 200 rows each, got left=%d right=%d", res.TotalLeftRows, res.TotalRightRows)
	}
	if res.ChangedRowCount != 1 || res.UnchangedRowCount != 199 {
		t.Fatalf("expected 1 changed / 199 unchanged, got changed=%d unchanged=%d", res.ChangedRowCount, res.UnchangedRowCount)
	}

	// Sampled mode (25%).
	sampledRes, err := eng.RunDataDiff(context.Background(), sc, DiffRequest{
		Left:       DiffTarget{Kind: "source", Name: "left_src"},
		Right:      DiffTarget{Kind: "workspace_table", Schema: "main", Table: "ws_right"},
		KeyColumns: []string{"id"},
		SamplePct:  25,
	})
	if err != nil {
		t.Fatalf("RunDataDiff sampled failed: %v", err)
	}
	if sampledRes.SamplePct != 25 {
		t.Fatalf("expected SamplePct=25, got %d", sampledRes.SamplePct)
	}
	if sampledRes.TotalLeftRows >= 200 || sampledRes.TotalRightRows >= 200 {
		t.Fatalf("expected sampled row counts < 200, got left=%d right=%d", sampledRes.TotalLeftRows, sampledRes.TotalRightRows)
	}
}

func TestRunDataDiff_SandboxAndValidationErrors(t *testing.T) {
	eng := New(10 * time.Second)
	eng.SandboxEnabled = true

	_, err := eng.RunDataDiff(context.Background(), SessionContext{}, DiffRequest{
		Left:       DiffTarget{Kind: "sql", SQL: "PRAGMA version"},
		Right:      DiffTarget{Kind: "sql", SQL: "SELECT 1 AS id"},
		KeyColumns: []string{"id"},
	})
	if err == nil || !strings.Contains(err.Error(), "not allowed in sandboxed mode") {
		t.Fatalf("expected sandbox validation error, got: %v", err)
	}

	_, err = eng.RunDataDiff(context.Background(), SessionContext{}, DiffRequest{
		Left:       DiffTarget{Kind: "sql", SQL: "SELECT 1 AS id"},
		Right:      DiffTarget{Kind: "sql", SQL: "SELECT 1 AS other_id"},
		KeyColumns: []string{"id"},
	})
	if err == nil || !strings.Contains(err.Error(), `key column "id" not found in right target`) {
		t.Fatalf("expected missing key column error, got: %v", err)
	}

	_, err = eng.RunDataDiff(context.Background(), SessionContext{}, DiffRequest{
		Left:       DiffTarget{Kind: "sql", SQL: "SELECT 1 AS id"},
		Right:      DiffTarget{Kind: "sql", SQL: "SELECT 1 AS id"},
		KeyColumns: nil,
	})
	if err == nil || !strings.Contains(err.Error(), "at least one key column is required") {
		t.Fatalf("expected missing keys error, got: %v", err)
	}
}
