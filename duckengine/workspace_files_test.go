package duckengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceDirRoundTrip(t *testing.T) {
	dir := t.TempDir()

	orig := &WorkspaceDir{
		Manifest: WorkspaceManifest{
			Version:     1,
			Name:        "Analytics Workspace",
			Description: "Plain-file Git-native workspace",
			Defaults: WorkspaceDefaults{
				SamplePct: 25,
				Timeout:   "30s",
			},
		},
		Sources: []WorkspaceSource{
			{
				Name:      "orders",
				Path:      "data/orders.parquet",
				Format:    "parquet",
				S3Profile: "prod-readonly",
			},
			{
				Name:         "warehouse",
				URI:          "uc://main.sales.events",
				UCConnection: "prod-uc",
			},
		},
		Queries: []WorkspaceQueryFile{
			{
				Filename: "daily_orders.sql",
				FrontMatter: QueryFrontMatter{
					Name:        "Daily Orders",
					Description: "Aggregate revenue by day",
					Params: []QueryParam{
						{Name: "min_total", Type: "number", Default: "10"},
						{Name: "status", Type: "string", Default: "paid"},
					},
				},
				SQL: "SELECT * FROM orders WHERE total >= {{min_total|number}} AND status = {{status|string}}",
			},
			{
				Filename: "plain.sql",
				SQL:      "SELECT 1 AS ok;\n",
			},
		},
		Notebooks: []WorkspaceNotebookFile{
			{
				Filename: "explore.ipynb",
				Raw:      json.RawMessage(`{"nbformat":4,"nbformat_minor":5,"metadata":{},"cells":[]}`),
			},
		},
		Charts: []WorkspaceChartFile{
			{
				Filename:  "revenue.yaml",
				Name:      "Revenue Over Time",
				ChartType: "line",
				SQLFile:   "queries/daily_orders.sql",
				XColumn:   "day",
				YColumn:   "revenue",
			},
		},
		Contracts: []WorkspaceContractFile{
			{
				Filename: "orders.yaml",
				Raw:      []byte("apiVersion: v3.0.1\nkind: DataContract\nname: Orders Contract\n"),
			},
		},
		Diffs: []WorkspaceDiffFile{
			{
				Filename:   "orders_vs_staging.yaml",
				Name:       "Orders Prod vs Staging",
				Left:       DiffTarget{Kind: "source", Name: "orders"},
				Right:      DiffTarget{Kind: "sql", SQL: "SELECT * FROM orders LIMIT 10"},
				KeyColumns: []string{"order_id"},
				SamplePct:  100,
			},
		},
	}

	if err := SaveWorkspaceDir(dir, orig); err != nil {
		t.Fatalf("SaveWorkspaceDir failed: %v", err)
	}

	loaded, err := LoadWorkspaceDir(dir)
	if err != nil {
		t.Fatalf("LoadWorkspaceDir failed: %v", err)
	}

	if loaded.Manifest.Name != orig.Manifest.Name || loaded.Manifest.Defaults.SamplePct != 25 || loaded.Manifest.Defaults.Timeout != "30s" {
		t.Fatalf("manifest mismatch: got %+v", loaded.Manifest)
	}
	if len(loaded.Sources) != 2 || loaded.Sources[0].S3Profile != "prod-readonly" || loaded.Sources[1].UCConnection != "prod-uc" {
		t.Fatalf("sources mismatch: got %+v", loaded.Sources)
	}
	sc := loaded.SessionContext()
	if len(sc.Sources) != 2 {
		t.Fatalf("expected 2 session sources, got %d", len(sc.Sources))
	}
	if sc.Sources[0].Path != filepath.Join(dir, "data/orders.parquet") {
		t.Fatalf("expected relative path resolved against workspace root, got %q", sc.Sources[0].Path)
	}

	if len(loaded.Queries) != 2 {
		t.Fatalf("expected 2 queries, got %d", len(loaded.Queries))
	}
	if loaded.Queries[0].FrontMatter.Name != "Daily Orders" || len(loaded.Queries[0].FrontMatter.Params) != 2 {
		t.Fatalf("query front-matter mismatch: got %+v", loaded.Queries[0].FrontMatter)
	}
	if !strings.Contains(loaded.Queries[0].SQL, "{{min_total|number}}") {
		t.Fatalf("query SQL mismatch: got %q", loaded.Queries[0].SQL)
	}

	if len(loaded.Notebooks) != 1 || loaded.Notebooks[0].Filename != "explore.ipynb" {
		t.Fatalf("notebooks mismatch: got %+v", loaded.Notebooks)
	}
	if len(loaded.Charts) != 1 || loaded.Charts[0].ChartType != "line" || loaded.Charts[0].SQLFile != "queries/daily_orders.sql" {
		t.Fatalf("charts mismatch: got %+v", loaded.Charts)
	}
	if len(loaded.Contracts) != 1 || loaded.Contracts[0].Name != "Orders Contract" {
		t.Fatalf("contracts mismatch: got %+v", loaded.Contracts)
	}
	if len(loaded.Diffs) != 1 || loaded.Diffs[0].Name != "Orders Prod vs Staging" || len(loaded.Diffs[0].KeyColumns) != 1 {
		t.Fatalf("diffs mismatch: got %+v", loaded.Diffs)
	}
}

func TestValidateSourcesYAMLRejectsInlineSecrets(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "secret",
			yaml: "- name: s\n  path: s3://b/f.parquet\n  secret: supersecret\n",
			want: "secret",
		},
		{
			name: "access_key",
			yaml: "- name: s\n  path: s3://b/f.parquet\n  access_key: AKIA123\n",
			want: "access_key",
		},
		{
			name: "password",
			yaml: "- name: s\n  path: s3://b/f.parquet\n  options:\n    password: pw\n",
			want: "password",
		},
		{
			name: "token",
			yaml: "sources:\n  - name: s\n    uri: uc://a.b.c\n    token: tok123\n",
			want: "token",
		},
		{
			name: "api_key",
			yaml: "- name: s\n  path: s3://b/f.parquet\n  api-key: key123\n",
			want: "api-key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateSourcesYAML([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("expected error for inline credential %q, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), "forbidden inline credential") {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("expected error to mention %q, got %v", tc.want, err)
			}
		})
	}

	// Valid secret-by-name reference should pass.
	valid := []byte("- name: s\n  path: s3://bucket/data.parquet\n  format: parquet\n  s3_profile: analytics-ro\n")
	sources, err := ValidateSourcesYAML(valid)
	if err != nil {
		t.Fatalf("expected valid sources.yaml to pass, got %v", err)
	}
	if len(sources) != 1 || sources[0].S3Profile != "analytics-ro" {
		t.Fatalf("unexpected parsed sources: %+v", sources)
	}
}

func TestParseSQLFrontMatter(t *testing.T) {
	t.Run("with front matter", func(t *testing.T) {
		raw := "---\r\nname: Revenue\r\nparams:\r\n  - name: region\r\n    type: string\r\n    default: US\r\n---\r\n\r\nSELECT * FROM sales WHERE region = {{region}}\r\n"
		fm, body, err := ParseSQLFrontMatter([]byte(raw))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fm.Name != "Revenue" || len(fm.Params) != 1 || fm.Params[0].Name != "region" || fm.Params[0].Default != "US" {
			t.Fatalf("front-matter mismatch: %+v", fm)
		}
		if strings.TrimSpace(body) != "SELECT * FROM sales WHERE region = {{region}}" {
			t.Fatalf("body mismatch: %q", body)
		}
	})

	t.Run("without front matter", func(t *testing.T) {
		raw := "SELECT 42 AS answer;\n"
		fm, body, err := ParseSQLFrontMatter([]byte(raw))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fm.Name != "" || len(fm.Params) != 0 {
			t.Fatalf("expected empty front-matter, got %+v", fm)
		}
		if body != raw {
			t.Fatalf("body mismatch: got %q", body)
		}
	})

	t.Run("unclosed front matter", func(t *testing.T) {
		raw := "---\nname: Broken\nSELECT 1;\n"
		if _, _, err := ParseSQLFrontMatter([]byte(raw)); err == nil {
			t.Fatal("expected error for unclosed front-matter")
		}
	})
}

func TestLoadWorkspaceDirRejectsBadSources(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, WorkspaceManifestFile), []byte("version: 1\nname: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, WorkspaceSourcesFile), []byte("- name: bad\n  path: data.csv\n  password: leak\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWorkspaceDir(dir); err == nil {
		t.Fatal("expected LoadWorkspaceDir to reject inline password in sources.yaml")
	}
}
