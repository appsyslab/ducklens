package duckengine

import (
	"context"
	"strings"
	"testing"
	"time"
)

func int64Ptr(v int64) *int64       { return &v }
func float64Ptr(v float64) *float64 { return &v }

func TestContractYAMLRoundTrip(t *testing.T) {
	orig := ContractSpec{
		APIVersion: "v3.0.1",
		Kind:       "DataContract",
		ID:         "orders-contract",
		Name:       "Orders Contract",
		Version:    "1.0.0",
		Dataset: ContractDataset{
			Target: DiffTarget{Kind: "source", Name: "orders"},
		},
		RowCount: &ContractRowCountRule{
			Min: int64Ptr(10),
			Max: int64Ptr(1000),
		},
		Schema: []ContractColumnRule{
			{
				Name:        "order_id",
				LogicalType: "BIGINT",
				Required:    true,
				Unique:      true,
				NullPctMax:  float64Ptr(0),
				Min:         "1",
				Max:         "999999",
			},
			{
				Name:          "status",
				LogicalType:   "VARCHAR",
				NullPctMax:    float64Ptr(5),
				AllowedValues: []string{"open", "closed"},
			},
		},
		Quality: []ContractQualityRule{
			{
				Name:     "positive_total",
				SQL:      "SELECT 1 FROM {{target}} WHERE total < 0",
				Severity: "error",
			},
			{
				Name:     "warn_high_total",
				SQL:      "SELECT 1 FROM {{target}} WHERE total > 10000",
				Severity: "warn",
			},
		},
	}

	raw, err := orig.MarshalYAML()
	if err != nil {
		t.Fatalf("MarshalYAML failed: %v", err)
	}
	if !strings.Contains(string(raw), "apiVersion: v3.0.1") || !strings.Contains(string(raw), "kind: DataContract") {
		t.Fatalf("unexpected YAML header:\n%s", string(raw))
	}

	parsed, err := ParseContractYAML(raw)
	if err != nil {
		t.Fatalf("ParseContractYAML failed: %v", err)
	}
	if parsed.Name != orig.Name || parsed.ID != orig.ID || parsed.Dataset.Target.Name != "orders" {
		t.Fatalf("round-trip mismatch: %+v", parsed)
	}
	if parsed.RowCount == nil || *parsed.RowCount.Min != 10 || *parsed.RowCount.Max != 1000 {
		t.Fatalf("rowCount mismatch: %+v", parsed.RowCount)
	}
	if len(parsed.Schema) != 2 || !parsed.Schema[0].Unique || len(parsed.Schema[1].AllowedValues) != 2 {
		t.Fatalf("schema mismatch: %+v", parsed.Schema)
	}
	if len(parsed.Quality) != 2 || parsed.Quality[1].Severity != "warn" {
		t.Fatalf("quality mismatch: %+v", parsed.Quality)
	}
}

func TestGenerateContractFromSummary(t *testing.T) {
	summary := SummaryResult{
		Columns: []SummaryColumn{
			{
				ColumnName:     "order_id",
				ColumnType:     "BIGINT",
				Count:          "100",
				ApproxUnique:   "100",
				NullPercentage: "0.00%",
				Min:            "1",
				Max:            "100",
			},
			{
				ColumnName:     "status",
				ColumnType:     "VARCHAR",
				Count:          "100",
				ApproxUnique:   "3",
				NullPercentage: "2.3",
				TopValues: []TopValue{
					{Value: "open", Count: 50, Pct: 50},
					{Value: "paid", Count: 30, Pct: 30},
					{Value: "refunded", Count: 20, Pct: 20},
				},
			},
		},
	}

	spec := GenerateContractFromSummary("Orders Daily", DiffTarget{Kind: "source", Name: "orders"}, summary)
	if spec.APIVersion != "v3.0.1" || spec.Kind != "DataContract" || spec.ID != "orders-daily" {
		t.Fatalf("unexpected spec metadata: %+v", spec)
	}
	if spec.RowCount == nil || spec.RowCount.Min == nil || *spec.RowCount.Min != 50 {
		t.Fatalf("expected rowCount.min=50, got %+v", spec.RowCount)
	}
	if len(spec.Schema) != 2 {
		t.Fatalf("expected 2 schema rules, got %d", len(spec.Schema))
	}

	idRule := spec.Schema[0]
	if !idRule.Required || !idRule.Unique || idRule.NullPctMax == nil || *idRule.NullPctMax != 0 {
		t.Fatalf("unexpected order_id rule: %+v", idRule)
	}
	if idRule.Min != "1" || idRule.Max != "100" {
		t.Fatalf("unexpected min/max: %s..%s", idRule.Min, idRule.Max)
	}

	statusRule := spec.Schema[1]
	if statusRule.Required || statusRule.Unique {
		t.Fatalf("status should not be required or unique: %+v", statusRule)
	}
	if statusRule.NullPctMax == nil || *statusRule.NullPctMax != 2.3 {
		t.Fatalf("unexpected status nullPctMax: %+v", statusRule.NullPctMax)
	}
	if len(statusRule.AllowedValues) != 3 {
		t.Fatalf("expected 3 allowedValues, got %+v", statusRule.AllowedValues)
	}
}

func TestRunContract_PassingAndFailingChecks(t *testing.T) {
	eng := New(10 * time.Second)
	target := DiffTarget{
		Kind: "sql",
		SQL: `
			SELECT * FROM (VALUES
				(1::INTEGER, 'open', 100.0::DOUBLE),
				(2::INTEGER, 'closed', 200.0::DOUBLE),
				(3::INTEGER, 'open', 300.0::DOUBLE)
			) AS t(id, status, amount)
		`,
	}

	passingSpec := ContractSpec{
		Name:    "Passing Contract",
		Dataset: ContractDataset{Target: target},
		RowCount: &ContractRowCountRule{
			Min: int64Ptr(3),
			Max: int64Ptr(5),
		},
		Schema: []ContractColumnRule{
			{Name: "id", LogicalType: "INTEGER", Required: true, Unique: true, NullPctMax: float64Ptr(0), Min: "1", Max: "10"},
			{Name: "status", LogicalType: "VARCHAR", Required: true, AllowedValues: []string{"open", "closed"}},
			{Name: "amount", LogicalType: "DOUBLE", Min: "0", Max: "500"},
		},
		Quality: []ContractQualityRule{
			{Name: "positive_amount", SQL: "SELECT 1 FROM {{target}} WHERE amount <= 0", Severity: "error"},
		},
	}

	passRes, err := eng.RunContract(context.Background(), SessionContext{}, passingSpec)
	if err != nil {
		t.Fatalf("RunContract (passing) failed: %v", err)
	}
	if !passRes.Passed || passRes.ErrorCount != 0 || passRes.WarnCount != 0 || passRes.RowCount != 3 {
		t.Fatalf("expected passing result, got %+v", passRes)
	}

	failingSpec := ContractSpec{
		Name:    "Failing Contract",
		Dataset: ContractDataset{Target: DiffTarget{Kind: "sql", SQL: `SELECT * FROM (VALUES (1::INTEGER, 'open', -5.0::DOUBLE), (1::INTEGER, 'invalid', 50.0::DOUBLE), (NULL::INTEGER, 'open', 10.0::DOUBLE)) AS t(id, status, amount)`}},
		RowCount: &ContractRowCountRule{
			Min: int64Ptr(10),
		},
		Schema: []ContractColumnRule{
			{Name: "id", LogicalType: "INTEGER", Required: true, Unique: true, NullPctMax: float64Ptr(0)},
			{Name: "status", LogicalType: "VARCHAR", AllowedValues: []string{"open", "closed"}},
			{Name: "amount", LogicalType: "DOUBLE", Min: "0"},
		},
		Quality: []ContractQualityRule{
			{Name: "no_negative_amount", SQL: "SELECT 1 FROM {{target}} WHERE amount < 0", Severity: "error"},
			{Name: "warn_small_amount", SQL: "SELECT 1 FROM {{target}} WHERE amount < 20", Severity: "warn"},
		},
	}

	failRes, err := eng.RunContract(context.Background(), SessionContext{}, failingSpec)
	if err != nil {
		t.Fatalf("RunContract (failing) failed: %v", err)
	}
	if failRes.Passed {
		t.Fatalf("expected failing result, got %+v", failRes)
	}
	if failRes.ErrorCount < 6 {
		t.Fatalf("expected at least 6 error checks, got %d (%+v)", failRes.ErrorCount, failRes.Checks)
	}
	if failRes.WarnCount != 1 {
		t.Fatalf("expected 1 warning check, got %d", failRes.WarnCount)
	}
}

func TestRunContract_SchemaDrift(t *testing.T) {
	eng := New(10 * time.Second)
	spec := ContractSpec{
		Name: "Drift Contract",
		Dataset: ContractDataset{
			Target: DiffTarget{
				Kind: "sql",
				SQL:  `SELECT 1::BIGINT AS id, 'hello' AS extra_col`,
			},
		},
		Schema: []ContractColumnRule{
			{Name: "id", LogicalType: "INTEGER"},
			{Name: "missing_col", LogicalType: "VARCHAR"},
		},
	}

	res, err := eng.RunContract(context.Background(), SessionContext{}, spec)
	if err != nil {
		t.Fatalf("RunContract drift failed: %v", err)
	}
	if res.Passed {
		t.Fatalf("expected drift failure, got %+v", res)
	}
	if len(res.SchemaChanges) != 3 {
		t.Fatalf("expected 3 schema changes (removed, type_changed, added), got %+v", res.SchemaChanges)
	}
	if res.ErrorCount != 2 || res.WarnCount != 1 {
		t.Fatalf("expected 2 errors and 1 warning, got errors=%d warns=%d", res.ErrorCount, res.WarnCount)
	}
	if !strings.Contains(res.DriftSummary, "schema drift") {
		t.Fatalf("expected drift summary to mention schema drift, got %q", res.DriftSummary)
	}
}

func TestRunContract_SandboxRejection(t *testing.T) {
	eng := New(10 * time.Second)
	eng.SandboxEnabled = true

	spec := ContractSpec{
		Name:    "Unsafe Quality",
		Dataset: ContractDataset{Target: DiffTarget{Kind: "sql", SQL: `SELECT 1 AS id`}},
		Quality: []ContractQualityRule{
			{Name: "evil", SQL: "SELECT * FROM read_csv_auto('/etc/passwd')", Severity: "error"},
		},
	}

	if _, err := eng.RunContract(context.Background(), SessionContext{}, spec); err == nil {
		t.Fatal("expected sandbox rejection for unsafe quality SQL")
	}

	badTarget := ContractSpec{
		Name:    "Unsafe Target",
		Dataset: ContractDataset{Target: DiffTarget{Kind: "sql", SQL: `SELECT * FROM read_csv_auto('/etc/passwd')`}},
	}
	if _, err := eng.RunContract(context.Background(), SessionContext{}, badTarget); err == nil {
		t.Fatal("expected sandbox rejection for unsafe target SQL")
	}
}
