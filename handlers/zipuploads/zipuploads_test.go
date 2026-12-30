package zipuploads

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectSupportedFormat(t *testing.T) {
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		{"orders.parquet", "parquet", true},
		{"nested/dir/SALES.CSV", "csv", true},
		{"events.csv.gz", "csv", true},
		{"data.tsv", "csv", true},
		{"logs.json", "json", true},
		{"EVENTS.JSON", "json", true},
		{"stream.ndjson", "json", true},
		{"rows.jsonl", "json", true},
		{"dump.json.gz", "json", true},
		{"  nested/dump.JSON.GZ  ", "json", true},
		{"report.xlsx", "xlsx", true},
		{"finance/Q1.XLSX", "xlsx", true},
		// Rejected extensions
		{"notes.txt", "", false},
		{"script.sh", "", false},
		{"malware.exe", "", false},
		{"nested.zip", "", false},
		{"warehouse.duckdb", "", false},
		{"local.db", "", false},
		{"app.sqlite", "", false},
		{"app.sqlite3", "", false},
		{"document.pdf", "", false},
		{"README", "", false},
	}

	for _, tc := range cases {
		got, ok := detectSupportedFormat(tc.name)
		if ok != tc.ok || got != tc.want {
			t.Errorf("detectSupportedFormat(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSafeRelativeZipPathAndJoin(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"events.json", "events.json"},
		{"sub/stream.ndjson", filepath.Join("sub", "stream.ndjson")},
		{`sub\report.xlsx`, filepath.Join("sub", "report.xlsx")},
	}
	root := t.TempDir()
	for _, tc := range valid {
		rel, err := safeRelativeZipPath(tc.in)
		if err != nil {
			t.Fatalf("safeRelativeZipPath(%q) unexpected error: %v", tc.in, err)
		}
		if rel != tc.want {
			t.Errorf("safeRelativeZipPath(%q) = %q, want %q", tc.in, rel, tc.want)
		}
		if _, err := safeJoinUnder(root, rel); err != nil {
			t.Errorf("safeJoinUnder(%q, %q) unexpected error: %v", root, rel, err)
		}
	}

	unsafe := []string{
		"",
		"../evil.json",
		"dir/../../evil.xlsx",
		"/etc/passwd.json",
		`\windows\system32\cmd.exe`,
		`C:\data\stream.ndjson`,
		".",
		"..",
	}
	for _, in := range unsafe {
		if _, err := safeRelativeZipPath(in); err == nil {
			t.Errorf("safeRelativeZipPath(%q) expected error, got nil", in)
		}
	}

	if _, err := safeJoinUnder(root, "../escape.json"); err == nil {
		t.Errorf("safeJoinUnder escape expected error, got nil")
	}
}

func TestExtractSupportedArchiveEntries(t *testing.T) {
	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	_, _ = gzw.Write([]byte(`{"id":1,"ok":true}` + "\n"))
	_ = gzw.Close()

	entries := []struct {
		name    string
		content []byte
		wantFmt string
		wantOK  bool
	}{
		{"data/events.json", []byte(`[{"id":1}]`), "json", true},
		{"data/stream.ndjson", []byte("{\"id\":1}\n{\"id\":2}\n"), "json", true},
		{"data/rows.jsonl", []byte("{\"id\":3}\n"), "json", true},
		{"data/dump.json.gz", gzBuf.Bytes(), "json", true},
		{"data/report.xlsx", []byte("PK\x03\x04fake-xlsx"), "xlsx", true},
		{"data/ignored.txt", []byte("skip me"), "", false},
		{"data/script.sh", []byte("#!/bin/sh\necho nope\n"), "", false},
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatalf("zip create %q: %v", e.name, err)
		}
		if _, err := w.Write(e.content); err != nil {
			t.Fatalf("zip write %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBuf.Bytes()), int64(zipBuf.Len()))
	if err != nil {
		t.Fatalf("zip open: %v", err)
	}

	destDir := t.TempDir()
	var totalWritten int64
	extracted := make(map[string]string)

	for _, f := range zr.File {
		rel, err := safeRelativeZipPath(f.Name)
		if err != nil {
			t.Fatalf("unexpected unsafe path %q: %v", f.Name, err)
		}
		fmtName, ok := detectSupportedFormat(f.Name)
		if !ok {
			continue
		}
		destPath, err := safeJoinUnder(destDir, rel)
		if err != nil {
			t.Fatalf("safeJoinUnder %q: %v", rel, err)
		}
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := extractSingleFile(f, destPath, &totalWritten); err != nil {
			t.Fatalf("extractSingleFile %q: %v", f.Name, err)
		}
		extracted[f.Name] = fmtName
	}

	wantCount := 0
	for _, e := range entries {
		gotFmt, wasExtracted := extracted[e.name]
		if e.wantOK {
			wantCount++
			if !wasExtracted || gotFmt != e.wantFmt {
				t.Errorf("entry %q: got (%q, %v), want (%q, true)", e.name, gotFmt, wasExtracted, e.wantFmt)
			}
		} else if wasExtracted {
			t.Errorf("entry %q should have been rejected, but was extracted as %q", e.name, gotFmt)
		}
	}
	if len(extracted) != wantCount {
		t.Fatalf("extracted %d entries, want %d", len(extracted), wantCount)
	}
	if totalWritten <= 0 {
		t.Fatalf("expected positive totalWritten, got %d", totalWritten)
	}
}
