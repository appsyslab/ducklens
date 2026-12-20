package fileuploads

import "testing"

func TestDetectSupportedFormat(t *testing.T) {
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		{"orders.parquet", "parquet", true},
		{"SALES.CSV", "csv", true},
		{"events.csv.gz", "csv", true},
		{"data.tsv", "csv", true},
		{"logs.json", "json", true},
		{"stream.ndjson", "json", true},
		{"rows.jsonl", "json", true},
		{"dump.json.gz", "json", true},
		{"report.xlsx", "xlsx", true},
		{"warehouse.duckdb", "duckdb", true},
		{"local.db", "duckdb", true},
		{"app.sqlite", "sqlite", true},
		{"app.sqlite3", "sqlite", true},
		{"archive.zip", "", false},
		{"script.sh", "", false},
		{"notes.txt", "", false},
	}

	for _, tc := range cases {
		got, ok := detectSupportedFormat(tc.name)
		if ok != tc.ok || got != tc.want {
			t.Errorf("detectSupportedFormat(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"../../etc/passwd.csv", "passwd.csv"},
		{`C:\temp\my sales (2026).parquet`, "my_sales__2026_.parquet"},
		{"..", "upload.dat"},
	}

	for _, tc := range cases {
		got := sanitizeFileName(tc.in)
		if got != tc.want {
			t.Errorf("sanitizeFileName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
