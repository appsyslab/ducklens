package duckengine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectLocalFormatDelta(t *testing.T) {
	root := t.TempDir()
	deltaDir := filepath.Join(root, "orders_delta")
	logDir := filepath.Join(deltaDir, "_delta_log")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatalf("mkdir _delta_log: %v", err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "00000000000000000000.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write delta commit: %v", err)
	}

	// 1. Table root directory
	fmtName, normPath, err := DetectLocalFormat(deltaDir)
	if err != nil {
		t.Fatalf("DetectLocalFormat(deltaDir) error: %v", err)
	}
	if fmtName != "delta" || normPath != deltaDir {
		t.Fatalf("got (%q, %q), want (\"delta\", %q)", fmtName, normPath, deltaDir)
	}

	// 2. Direct _delta_log directory normalizes to parent table root
	fmtName, normPath, err = DetectLocalFormat(logDir)
	if err != nil {
		t.Fatalf("DetectLocalFormat(logDir) error: %v", err)
	}
	if fmtName != "delta" || normPath != deltaDir {
		t.Fatalf("got (%q, %q), want (\"delta\", %q)", fmtName, normPath, deltaDir)
	}

	// 3. Checkpoint-only _delta_log directory
	cpDir := filepath.Join(root, "checkpoint_delta")
	cpLogDir := filepath.Join(cpDir, "_delta_log")
	if err := os.MkdirAll(cpLogDir, 0o755); err != nil {
		t.Fatalf("mkdir checkpoint _delta_log: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cpLogDir, "00000000000000000010.checkpoint.parquet"), []byte("PAR1"), 0o644); err != nil {
		t.Fatalf("write delta checkpoint: %v", err)
	}
	fmtName, normPath, err = DetectLocalFormat(cpDir)
	if err != nil {
		t.Fatalf("DetectLocalFormat(cpDir) error: %v", err)
	}
	if fmtName != "delta" || normPath != cpDir {
		t.Fatalf("got (%q, %q), want (\"delta\", %q)", fmtName, normPath, cpDir)
	}
}

func TestDetectLocalFormatIceberg(t *testing.T) {
	root := t.TempDir()

	// 1. Iceberg table with version-hint.text resolves to table root
	withHint := filepath.Join(root, "iceberg_hint")
	metaHint := filepath.Join(withHint, "metadata")
	if err := os.MkdirAll(metaHint, 0o755); err != nil {
		t.Fatalf("mkdir metadata: %v", err)
	}
	if err := os.WriteFile(filepath.Join(metaHint, "version-hint.text"), []byte("2"), 0o644); err != nil {
		t.Fatalf("write version-hint: %v", err)
	}
	if err := os.WriteFile(filepath.Join(metaHint, "v2.metadata.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write v2 metadata: %v", err)
	}

	fmtName, normPath, err := DetectLocalFormat(withHint)
	if err != nil {
		t.Fatalf("DetectLocalFormat(withHint) error: %v", err)
	}
	if fmtName != "iceberg" || normPath != withHint {
		t.Fatalf("got (%q, %q), want (\"iceberg\", %q)", fmtName, normPath, withHint)
	}

	// 2. Iceberg table without version-hint.text resolves to latest *.metadata.json (numeric version)
	noHint := filepath.Join(root, "iceberg_no_hint")
	metaNoHint := filepath.Join(noHint, "metadata")
	if err := os.MkdirAll(metaNoHint, 0o755); err != nil {
		t.Fatalf("mkdir metadata: %v", err)
	}
	for _, name := range []string{"v1.metadata.json", "v2.metadata.json", "v10.metadata.json"} {
		if err := os.WriteFile(filepath.Join(metaNoHint, name), []byte(`{}`), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	wantLatest := filepath.Join(metaNoHint, "v10.metadata.json")
	fmtName, normPath, err = DetectLocalFormat(noHint)
	if err != nil {
		t.Fatalf("DetectLocalFormat(noHint) error: %v", err)
	}
	if fmtName != "iceberg" || normPath != wantLatest {
		t.Fatalf("got (%q, %q), want (\"iceberg\", %q)", fmtName, normPath, wantLatest)
	}

	// 3. Direct *.metadata.json file path
	fmtName, normPath, err = DetectLocalFormat(wantLatest)
	if err != nil {
		t.Fatalf("DetectLocalFormat(direct metadata.json) error: %v", err)
	}
	if fmtName != "iceberg" || normPath != wantLatest {
		t.Fatalf("got (%q, %q), want (\"iceberg\", %q)", fmtName, normPath, wantLatest)
	}
}

func TestDetectLocalFormatRegularFilesGlobsAndDirs(t *testing.T) {
	root := t.TempDir()

	pqFile := filepath.Join(root, "sales.parquet")
	if err := os.WriteFile(pqFile, []byte("PAR1"), 0o644); err != nil {
		t.Fatalf("write parquet: %v", err)
	}
	csvFile := filepath.Join(root, "events.csv")
	if err := os.WriteFile(csvFile, []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	cases := []struct {
		in       string
		wantFmt  string
		wantPath string
	}{
		{pqFile, "parquet", pqFile},
		{csvFile, "csv", csvFile},
		{filepath.Join(root, "logs.tsv"), "csv", filepath.Join(root, "logs.tsv")},
		{filepath.Join(root, "archive.csv.gz"), "csv", filepath.Join(root, "archive.csv.gz")},
		{filepath.Join(root, "*.parquet"), "parquet", filepath.Join(root, "*.parquet")},
		{filepath.Join(root, "*.csv"), "csv", filepath.Join(root, "*.csv")},
	}

	for _, tc := range cases {
		gotFmt, gotPath, err := DetectLocalFormat(tc.in)
		if err != nil {
			t.Fatalf("DetectLocalFormat(%q) unexpected error: %v", tc.in, err)
		}
		if gotFmt != tc.wantFmt || gotPath != tc.wantPath {
			t.Fatalf("DetectLocalFormat(%q) = (%q, %q), want (%q, %q)", tc.in, gotFmt, gotPath, tc.wantFmt, tc.wantPath)
		}
	}

	// Plain directory of parquet files -> glob
	pqDir := filepath.Join(root, "pq_dir")
	if err := os.MkdirAll(pqDir, 0o755); err != nil {
		t.Fatalf("mkdir pq_dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pqDir, "part-0.parquet"), []byte("PAR1"), 0o644); err != nil {
		t.Fatalf("write part-0.parquet: %v", err)
	}
	gotFmt, gotPath, err := DetectLocalFormat(pqDir)
	if err != nil {
		t.Fatalf("DetectLocalFormat(pqDir) error: %v", err)
	}
	if gotFmt != "parquet" || gotPath != filepath.Join(pqDir, "*.parquet") {
		t.Fatalf("got (%q, %q), want (\"parquet\", %q)", gotFmt, gotPath, filepath.Join(pqDir, "*.parquet"))
	}

	// Empty directory returns error
	emptyDir := filepath.Join(root, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir empty: %v", err)
	}
	if _, _, err := DetectLocalFormat(emptyDir); err == nil {
		t.Fatalf("expected error for empty directory")
	}
}

func TestDetectZipTableRoots(t *testing.T) {
	// 1. Archive-root Delta table with macOS metadata noise
	rootDelta := DetectZipTableRoots([]string{
		"__MACOSX/_delta_log/._00000000000000000000.json",
		"_delta_log/._00000000000000000000.json",
		"_delta_log/00000000000000000000.json",
		"part-00000.parquet",
	})
	if len(rootDelta) != 1 || rootDelta[0].Prefix != "" || rootDelta[0].Format != "delta" {
		t.Fatalf("unexpected archive-root delta roots: %+v", rootDelta)
	}

	// 2. Nested Delta + Iceberg + standalone CSV + __MACOSX noise
	mixed := DetectZipTableRoots([]string{
		"__MACOSX/warehouse/orders/_delta_log/._00000000000000000000.json",
		"warehouse/orders/_delta_log/00000000000000000000.json",
		"warehouse/orders/part-00000.parquet",
		"warehouse/events/metadata/v1.metadata.json",
		"warehouse/events/data/00000.parquet",
		"standalone/metrics.csv",
	})
	if len(mixed) != 2 {
		t.Fatalf("expected 2 detected table roots, got %+v", mixed)
	}
	if mixed[0].Prefix != "warehouse/events" || mixed[0].Format != "iceberg" {
		t.Fatalf("unexpected root[0]: %+v", mixed[0])
	}
	if mixed[1].Prefix != "warehouse/orders" || mixed[1].Format != "delta" {
		t.Fatalf("unexpected root[1]: %+v", mixed[1])
	}

	if !IsUnderZipPrefix("warehouse/orders/part-00000.parquet", "warehouse/orders") {
		t.Fatalf("expected entry to be under warehouse/orders")
	}
	if IsUnderZipPrefix("standalone/metrics.csv", "warehouse/orders") {
		t.Fatalf("did not expect standalone/metrics.csv to be under warehouse/orders")
	}
	if !IsUnderZipPrefix("part-00000.parquet", "") {
		t.Fatalf("expected archive-root prefix to match all entries")
	}
}
