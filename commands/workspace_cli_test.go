package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	manifest := "version: 1\nname: test-ws\ndescription: Test Workspace\n"
	if err := os.WriteFile(filepath.Join(dir, "ducklens.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	csvLeft := "id,name,amount\n1,alice,10\n2,bob,20\n"
	csvRight := "id,name,amount\n1,alice,10\n2,bob,25\n3,carol,30\n"
	if err := os.WriteFile(filepath.Join(dir, "left.csv"), []byte(csvLeft), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "right.csv"), []byte(csvRight), 0o644); err != nil {
		t.Fatal(err)
	}

	sources := "- name: left_orders\n  path: left.csv\n  format: csv\n- name: right_orders\n  path: right.csv\n  format: csv\n"
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(sources), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, sub := range []string{"queries", "contracts", "diffs"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRunOpenCLI(t *testing.T) {
	dir := setupTestWorkspace(t)

	var out, errBuf bytes.Buffer
	opts, code := RunOpenCLI([]string{dir, "--port", "9001", "--read-only", "--json"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
	}
	if opts.Port != 9001 || !opts.ReadOnly {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	var summary OpenSummary
	if err := json.Unmarshal(out.Bytes(), &summary); err != nil {
		t.Fatalf("invalid JSON output: %v (%s)", err, out.String())
	}
	if summary.Name != "test-ws" || summary.Sources != 2 || !summary.ReadOnly {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	// Missing directory should exit 2.
	out.Reset()
	errBuf.Reset()
	if _, code := RunOpenCLI([]string{filepath.Join(dir, "does-not-exist")}, &out, &errBuf); code != ExitError {
		t.Fatalf("expected exit 2 for missing workspace, got %d", code)
	}

	// Invalid port should exit 2.
	out.Reset()
	errBuf.Reset()
	if _, code := RunOpenCLI([]string{dir, "--port", "99999"}, &out, &errBuf); code != ExitError {
		t.Fatalf("expected exit 2 for invalid port, got %d", code)
	}
}

func TestRunQueryCLI(t *testing.T) {
	dir := setupTestWorkspace(t)
	queryPath := filepath.Join(dir, "queries", "filter.sql")
	sqlFile := "---\nname: Filter Orders\nparams:\n  - name: min_amount\n    type: number\n    default: \"5\"\n---\nSELECT id, name, amount FROM left_orders WHERE amount >= {{min_amount|number}} ORDER BY id\n"
	if err := os.WriteFile(queryPath, []byte(sqlFile), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run with --param override and --json
	var out, errBuf bytes.Buffer
	code := RunQueryCLI([]string{queryPath, "--workspace", dir, "--param", "min_amount=15", "--json"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
	}
	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, out.String())
	}
	if rc, ok := res["row_count"].(float64); !ok || rc != 1 {
		t.Fatalf("expected row_count=1, got %v", res["row_count"])
	}

	// Run with --format csv
	out.Reset()
	errBuf.Reset()
	code = RunQueryCLI([]string{queryPath, "--workspace", dir, "--format", "csv"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "id,name,amount") || !strings.Contains(out.String(), "alice") {
		t.Fatalf("unexpected CSV output: %s", out.String())
	}

	// Run with --output .parquet
	pqPath := filepath.Join(dir, "out.parquet")
	out.Reset()
	errBuf.Reset()
	code = RunQueryCLI([]string{queryPath, "--workspace", dir, "--output", pqPath}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0 for parquet output, got %d (stderr: %s)", code, errBuf.String())
	}
	if fi, err := os.Stat(pqPath); err != nil || fi.Size() == 0 {
		t.Fatalf("expected non-empty parquet file at %s (err=%v)", pqPath, err)
	}

	// Run with --output .json
	jsPath := filepath.Join(dir, "out.json")
	out.Reset()
	errBuf.Reset()
	code = RunQueryCLI([]string{queryPath, "--workspace", dir, "--output", jsPath}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0 for json output, got %d (stderr: %s)", code, errBuf.String())
	}
	if fi, err := os.Stat(jsPath); err != nil || fi.Size() == 0 {
		t.Fatalf("expected non-empty json file at %s (err=%v)", jsPath, err)
	}

	// Invalid SQL should exit 2.
	badSQL := filepath.Join(dir, "queries", "bad.sql")
	if err := os.WriteFile(badSQL, []byte("SELECT * FROM nonexistent_table_xyz"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := RunQueryCLI([]string{badSQL, "--workspace", dir}, &out, &errBuf); code != ExitError {
		t.Fatalf("expected exit 2 for bad SQL, got %d", code)
	}
}

func TestRunCheckCLI(t *testing.T) {
	dir := setupTestWorkspace(t)

	passYAML := `apiVersion: v3.0.1
kind: DataContract
name: Left Orders Pass
dataset:
  target:
    kind: source
    name: left_orders
rowCount:
  min: 1
schema:
  - name: id
    required: true
    unique: true
`
	passPath := filepath.Join(dir, "contracts", "pass.yaml")
	if err := os.WriteFile(passPath, []byte(passYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := RunCheckCLI([]string{passPath, "--workspace", dir, "--json"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0 for passing contract, got %d (stderr: %s, stdout: %s)", code, errBuf.String(), out.String())
	}
	var report CheckReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON report: %v (%s)", err, out.String())
	}
	if !report.Passed || report.Total != 1 || report.Failed != 0 {
		t.Fatalf("unexpected pass report: %+v", report)
	}

	failYAML := `apiVersion: v3.0.1
kind: DataContract
name: Left Orders Fail
dataset:
  target:
    kind: source
    name: left_orders
rowCount:
  min: 100
`
	failPath := filepath.Join(dir, "contracts", "fail.yaml")
	if err := os.WriteFile(failPath, []byte(failYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Running directory with one passing and one failing contract exits 1.
	out.Reset()
	errBuf.Reset()
	code = RunCheckCLI([]string{filepath.Join(dir, "contracts"), "--workspace", dir, "--json"}, &out, &errBuf)
	if code != ExitCheckFailed {
		t.Fatalf("expected exit 1 for failing contract, got %d (stderr: %s, stdout: %s)", code, errBuf.String(), out.String())
	}

	// Warning with --strict exits 1; without --strict exits 0.
	warnYAML := `apiVersion: v3.0.1
kind: DataContract
name: Left Orders Warn
dataset:
  target:
    kind: source
    name: left_orders
quality:
  - name: high_amount_warn
    sql: "SELECT 1 FROM {{target}} WHERE amount > 15"
    severity: warn
`
	warnPath := filepath.Join(dir, "warn.yaml")
	if err := os.WriteFile(warnPath, []byte(warnYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := RunCheckCLI([]string{warnPath, "--workspace", dir}, &out, &errBuf); code != ExitOK {
		t.Fatalf("expected exit 0 for warn without --strict, got %d (stderr: %s, stdout: %s)", code, errBuf.String(), out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := RunCheckCLI([]string{warnPath, "--workspace", dir, "--strict"}, &out, &errBuf); code != ExitCheckFailed {
		t.Fatalf("expected exit 1 for warn with --strict, got %d (stderr: %s, stdout: %s)", code, errBuf.String(), out.String())
	}
}

func TestRunDiffCLI(t *testing.T) {
	dir := setupTestWorkspace(t)

	// Identical diff with --fail-on-diff exits 0.
	var out, errBuf bytes.Buffer
	code := RunDiffCLI([]string{
		"--left", "source:left_orders",
		"--right", "source:left_orders",
		"--keys", "id",
		"--workspace", dir,
		"--fail-on-diff",
		"--json",
	}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0 for identical diff, got %d (stderr: %s)", code, errBuf.String())
	}

	// Different targets without --fail-on-diff exits 0.
	out.Reset()
	errBuf.Reset()
	code = RunDiffCLI([]string{
		"--left", "source:left_orders",
		"--right", "source:right_orders",
		"--keys", "id",
		"--workspace", dir,
	}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("expected exit 0 without --fail-on-diff, got %d (stderr: %s)", code, errBuf.String())
	}

	// Different targets with --fail-on-diff exits 1.
	diffYAML := "name: Left vs Right\nleft:\n  kind: source\n  name: left_orders\nright:\n  kind: source\n  name: right_orders\nkey_columns:\n  - id\nsample_pct: 100\n"
	diffPath := filepath.Join(dir, "diffs", "orders.yaml")
	if err := os.WriteFile(diffPath, []byte(diffYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = RunDiffCLI([]string{diffPath, "--workspace", dir, "--fail-on-diff", "--json"}, &out, &errBuf)
	if code != ExitCheckFailed {
		t.Fatalf("expected exit 1 with --fail-on-diff, got %d (stderr: %s, stdout: %s)", code, errBuf.String(), out.String())
	}

	// Missing required flags exits 2.
	out.Reset()
	errBuf.Reset()
	if code := RunDiffCLI([]string{"--left", "source:left_orders"}, &out, &errBuf); code != ExitError {
		t.Fatalf("expected exit 2 for invalid diff args, got %d", code)
	}
}
