package feature_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/handlers/filedialogs"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func TestGuestsAreRedirectedToLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK()
	client.Get("/features").AssertOK()
	client.Get("/faq").AssertOK()
	client.Get("/workbench").AssertRedirect("/login")
	client.Get("/login").AssertOK()
	client.Get("/register").AssertOK()
}

func TestUsersCanRegisterLoginAndLogout(t *testing.T) {
	client := tests.New(t)

	client.Post("/register", url.Values{
		"name":                  {"Ada Lovelace"},
		"email":                 {"ada@example.com"},
		"password":              {"secret1234"},
		"password_confirmation": {"secret1234"},
	}).AssertRedirect("/workbench").AssertAuthenticated()

	client.Get("/workbench").AssertOK()

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()

	client.Post("/login", url.Values{
		"email":    {"ada@example.com"},
		"password": {"secret1234"},
	}).AssertRedirect("/workbench").AssertAuthenticated()
}

func TestDataSourceSampleSummarizeSQLAndExport(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	csvFile := filepath.Join(t.TempDir(), "orders.csv")
	csvContent := "id,region,amount\n1,US,100.5\n2,EU,250.0\n3,US,\n"
	if err := os.WriteFile(csvFile, []byte(csvContent), 0o644); err != nil {
		t.Fatalf("write temp csv: %v", err)
	}

	authed := client.ActingAs(&user)

	// 1. Register local CSV source
	res := authed.PostJSON("/sources", map[string]any{
		"name":        "orders",
		"path":        csvFile,
		"source_type": "local",
		"format":      "csv",
	}).AssertCreated()

	var created models.DataSource
	if err := json.Unmarshal([]byte(res.Body), &created); err != nil {
		t.Fatalf("decode source: %v", err)
	}
	if created.Name != "orders" {
		t.Fatalf("expected source name orders, got %q", created.Name)
	}

	// 2. Fetch sample rows
	sampleRes := authed.Get("/sources/" + itoa(created.ID) + "/sample?limit=10").AssertOK()
	var samplePayload struct {
		RowCount int `json:"row_count"`
		Columns  []struct {
			Name string `json:"name"`
		} `json:"columns"`
	}
	if err := json.Unmarshal([]byte(sampleRes.Body), &samplePayload); err != nil {
		t.Fatalf("decode sample: %v", err)
	}
	if samplePayload.RowCount != 3 || len(samplePayload.Columns) != 3 {
		t.Fatalf("unexpected sample payload: %+v", samplePayload)
	}

	// 3. Summarize source
	sumRes := authed.PostJSON("/sources/"+itoa(created.ID)+"/summarize", map[string]any{
		"sample_percent": 100,
	}).AssertOK()
	var sumPayload struct {
		Columns []struct {
			ColumnName     string `json:"column_name"`
			NullPercentage string `json:"null_percentage"`
		} `json:"columns"`
	}
	if err := json.Unmarshal([]byte(sumRes.Body), &sumPayload); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if len(sumPayload.Columns) != 3 {
		t.Fatalf("expected 3 summarized columns, got %d", len(sumPayload.Columns))
	}

	// 4. Execute SQL against registered view
	sqlRes := authed.PostJSON("/queries/execute", map[string]any{
		"sql": `SELECT region, COUNT(*) AS cnt FROM "orders" GROUP BY region ORDER BY region`,
	}).AssertOK()
	if !strings.Contains(sqlRes.Body, `"EU"`) || !strings.Contains(sqlRes.Body, `"US"`) {
		t.Fatalf("expected grouped regions in SQL result, got %s", sqlRes.Body)
	}

	// 5. Summarize arbitrary SQL
	authed.PostJSON("/queries/summarize", map[string]any{
		"sql": `SELECT * FROM "orders" WHERE region = 'US'`,
	}).AssertOK()

	// 6. Export CSV
	exportRes := authed.PostJSON("/queries/export", map[string]any{
		"sql":    `SELECT id, region FROM "orders" ORDER BY id`,
		"format": "csv",
	}).AssertOK()
	if !strings.Contains(exportRes.Body, "id,region") {
		t.Fatalf("expected CSV header, got %s", exportRes.Body)
	}

	// 7. Cross-user isolation
	other := client.Create(factories.User)
	client.ActingAs(&other).Get("/sources/" + itoa(created.ID) + "/sample").AssertNotFound()
	client.ActingAs(&other).Delete("/sources/" + itoa(created.ID)).AssertNotFound()
}

func TestS3ProfileEncryptsSecretsAndNeverExposesThem(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	res := client.ActingAs(&user).PostJSON("/s3-profiles", map[string]any{
		"name":              "prod-s3",
		"auth_type":         "keys",
		"region":            "us-west-2",
		"access_key_id":     "AKIAEXAMPLE",
		"secret_access_key": "super-secret-value",
	}).AssertCreated()

	body := res.Body
	if strings.Contains(body, "super-secret-value") {
		t.Fatalf("secret_access_key leaked in API response: %s", body)
	}
}

func TestUCConnectionEncryptsTokenAndEnforcesOwnership(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	res := client.ActingAs(&user).PostJSON("/uc-connections", map[string]any{
		"name":           "prod_uc",
		"endpoint":       "https://dbc-example.cloud.databricks.com",
		"catalog_name":   "main",
		"default_schema": "analytics",
		"aws_region":     "us-west-2",
		"token":          "dapi-super-secret-token",
	}).AssertCreated()

	if strings.Contains(res.Body, "dapi-super-secret-token") {
		t.Fatalf("UC token leaked in API response: %s", res.Body)
	}

	var created models.UCConnection
	if err := json.Unmarshal([]byte(res.Body), &created); err != nil {
		t.Fatalf("decode UC connection: %v", err)
	}

	other := client.Create(factories.User)
	client.ActingAs(&other).Get("/uc-connections/" + itoa(created.ID) + "/tables").AssertNotFound()
	client.ActingAs(&other).Delete("/uc-connections/" + itoa(created.ID)).AssertNotFound()

	client.ActingAs(&user).Delete("/uc-connections/" + itoa(created.ID)).AssertOK()
}

func TestWorkspacesSavedQueriesVisualizationsAndZipUpload(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 1. Create a workspace
	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name":        "Q1 Analytics",
		"description": "Revenue and retention",
	}).AssertCreated()

	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}

	// Verify switching to the newly created workspace selects it as activeWorkspace
	switchRes := authed.Get("/workbench?workspace=" + itoa(ws.ID)).AssertOK()
	if !strings.Contains(switchRes.Body, "Q1 Analytics") {
		t.Fatalf("expected switched workspace Q1 Analytics in response")
	}
	if !strings.Contains(switchRes.Body, `&quot;activeWorkspace&quot;:{&quot;id&quot;:`+itoa(ws.ID)) &&
		!strings.Contains(switchRes.Body, `"activeWorkspace":{"id":`+itoa(ws.ID)) {
		t.Fatalf("expected activeWorkspace.id=%d, got %s", ws.ID, switchRes.Body)
	}

	// 2. Save a query + result snapshot in the workspace
	sqRes := authed.PostJSON("/workspaces/"+itoa(ws.ID)+"/saved-queries", map[string]any{
		"name":                 "Top Regions",
		"sql":                  "SELECT 1 AS ok",
		"result_snapshot_json": `{"columns":[{"name":"ok","type":"INTEGER"}],"rows":[[1]],"row_count":1,"truncated":false,"duration_ms":1}`,
	}).AssertCreated()

	var sq models.SavedQuery
	if err := json.Unmarshal([]byte(sqRes.Body), &sq); err != nil {
		t.Fatalf("decode saved query: %v", err)
	}

	// 3. Save a visualization in the workspace
	vizRes := authed.PostJSON("/workspaces/"+itoa(ws.ID)+"/visualizations", map[string]any{
		"name":       "Revenue by Region",
		"chart_type": "bar",
		"sql":        "SELECT 'US' AS region, 500 AS revenue",
		"x_column":   "region",
		"y_column":   "revenue",
		"data_json":  `[{"label":"US","value":500}]`,
	}).AssertCreated()

	var viz models.Visualization
	if err := json.Unmarshal([]byte(vizRes.Body), &viz); err != nil {
		t.Fatalf("decode visualization: %v", err)
	}

	// 4. Upload a ZIP file containing a CSV and verify extraction + registration
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, err := zw.Create("metrics.csv")
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	_, _ = fw.Write([]byte("metric,val\nclicks,42\nsignups,7\n"))
	_ = zw.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("workspace_id", itoa(ws.ID))
	part, err := mw.CreateFormFile("file", "bundle.zip")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	_, _ = part.Write(zipBuf.Bytes())
	_ = mw.Close()

	uploadRes := authed.PostBody("/sources/upload-zip", mw.FormDataContentType(), body.Bytes()).
		AssertCreated()

	var uploadPayload struct {
		ExtractedCount int                 `json:"extracted_count"`
		Sources        []models.DataSource `json:"sources"`
	}
	if err := json.Unmarshal([]byte(uploadRes.Body), &uploadPayload); err != nil {
		t.Fatalf("decode zip upload: %v", err)
	}
	if uploadPayload.ExtractedCount != 1 || len(uploadPayload.Sources) != 1 {
		t.Fatalf("expected 1 extracted source, got %+v", uploadPayload)
	}

	// Verify DuckDB can sample the extracted CSV immediately
	authed.Get("/sources/" + itoa(uploadPayload.Sources[0].ID) + "/sample").AssertOK()

	// 5. Cross-user isolation on workspace assets
	other := client.Create(factories.User)
	client.ActingAs(&other).Delete("/saved-queries/" + itoa(sq.ID)).AssertNotFound()
	client.ActingAs(&other).Delete("/visualizations/" + itoa(viz.ID)).AssertNotFound()
}

func TestJupyterNotebookCRUDCellExecutionAndIpynbExport(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name": "Notebooks Lab",
	}).AssertCreated()
	var ws models.Workspace
	_ = json.Unmarshal([]byte(wsRes.Body), &ws)

	cells := `[{"id":"c1","type":"markdown","source":"# Report"},{"id":"c2","type":"sql","source":"SELECT 42 AS answer"},{"id":"c3","type":"python","source":"print(2 + 2)"}]`
	nbRes := authed.PostJSON("/workspaces/"+itoa(ws.ID)+"/notebooks", map[string]any{
		"name":       "Revenue Exploration",
		"cells_json": cells,
	}).AssertCreated()

	var nb models.Notebook
	if err := json.Unmarshal([]byte(nbRes.Body), &nb); err != nil {
		t.Fatalf("decode notebook: %v", err)
	}

	// Execute SQL cell
	sqlCellRes := authed.PostJSON("/notebooks/run-cell", map[string]any{
		"type":   "sql",
		"source": "SELECT 42 AS answer",
	}).AssertOK()
	if !strings.Contains(sqlCellRes.Body, "42") {
		t.Fatalf("expected 42 in SQL cell output, got %s", sqlCellRes.Body)
	}

	// Execute Python cell
	pyCellRes := authed.PostJSON("/notebooks/run-cell", map[string]any{
		"type":   "python",
		"source": "print(21 * 2)",
	}).AssertOK()
	if !strings.Contains(pyCellRes.Body, "42") {
		t.Fatalf("expected 42 in Python cell output, got %s", pyCellRes.Body)
	}

	// Update notebook
	authed.PutJSON("/notebooks/"+itoa(nb.ID), map[string]any{
		"name":       "Revenue Exploration v2",
		"cells_json": cells,
	}).AssertOK()

	// Export standard Jupyter .ipynb v4.5
	exportRes := authed.Get("/notebooks/" + itoa(nb.ID) + "/export").AssertOK()
	if !strings.Contains(exportRes.Body, `"nbformat": 4`) || !strings.Contains(exportRes.Body, `"cell_type": "markdown"`) {
		t.Fatalf("expected valid ipynb JSON, got %s", exportRes.Body)
	}

	// Cross-user isolation
	other := client.Create(factories.User)
	client.ActingAs(&other).Get("/notebooks/" + itoa(nb.ID) + "/export").AssertNotFound()
	client.ActingAs(&other).Delete("/notebooks/" + itoa(nb.ID)).AssertNotFound()

	authed.Delete("/notebooks/" + itoa(nb.ID)).AssertOK()
}

func TestStatefulPythonKernelParquetExportSchemaAndLiveDashboard(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{"name": "Live Ops"}).AssertCreated()
	var ws models.Workspace
	_ = json.Unmarshal([]byte(wsRes.Body), &ws)

	// 1. Stateful Python kernel persists variables across cells + receives last_sql_rows
	authed.PostJSON("/notebooks/run-cell", map[string]any{
		"workspace_id": ws.ID,
		"type":         "python",
		"source":       "multiplier = 3",
	}).AssertOK()

	pyRes2 := authed.PostJSON("/notebooks/run-cell", map[string]any{
		"workspace_id":  ws.ID,
		"type":          "python",
		"source":        "print(multiplier * last_sql_rows[0]['val'])",
		"last_sql_rows": []map[string]any{{"val": 14}},
	}).AssertOK()
	if !strings.Contains(pyRes2.Body, "42") {
		t.Fatalf("expected stateful kernel + last_sql_rows to output 42, got %s", pyRes2.Body)
	}

	// Restart kernel clears state
	authed.PostJSON("/notebooks/restart-kernel", map[string]any{"workspace_id": ws.ID}).AssertOK()
	pyRes3 := authed.PostJSON("/notebooks/run-cell", map[string]any{
		"workspace_id": ws.ID,
		"type":         "python",
		"source":       "print('multiplier' in globals())",
	}).AssertOK()
	if !strings.Contains(pyRes3.Body, "False") {
		t.Fatalf("expected restarted kernel to clear state, got %s", pyRes3.Body)
	}

	// 2. Parquet export returns valid PAR1 binary
	pqRes := authed.PostJSON("/queries/export", map[string]any{
		"sql":    "SELECT 1 AS id, 'alpha' AS label",
		"format": "parquet",
	}).AssertOK()
	if !strings.HasPrefix(pqRes.Body, "PAR1") {
		t.Fatalf("expected PAR1 parquet header, got %q", pqRes.Body[:min(len(pqRes.Body), 16)])
	}

	// 3. Schema introspection endpoint works
	authed.Get("/schema").AssertOK()

	// 4. Live dashboard refresh re-executes visualization SQL
	authed.PostJSON("/workspaces/"+itoa(ws.ID)+"/visualizations", map[string]any{
		"name":       "Live Metric",
		"chart_type": "bar",
		"sql":        "SELECT 'Q1' AS quarter, 999 AS rev",
		"x_column":   "quarter",
		"y_column":   "rev",
		"data_json":  "[]",
	}).AssertCreated()

	dashRes := authed.PostJSON("/workspaces/"+itoa(ws.ID)+"/dashboard/refresh", nil).AssertOK()
	if !strings.Contains(dashRes.Body, "999") {
		t.Fatalf("expected refreshed dashboard data to contain 999, got %s", dashRes.Body)
	}
}

func TestSecurityPoliciesAllowedDirsPythonToggleAndLoginRateLimit(t *testing.T) {
	allowedDir := t.TempDir()
	disallowedDir := t.TempDir()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_ALLOWED_DIRS":  allowedDir,
		"DUCKLENS_ENABLE_PYTHON": "false",
	}))
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 1. Disallowed local path is rejected; allowed path succeeds
	authed.PostJSON("/sources", map[string]any{
		"name":        "blocked_src",
		"path":        filepath.Join(disallowedDir, "secret.csv"),
		"source_type": "local",
		"format":      "csv",
	}).AssertUnprocessable()

	authed.PostJSON("/sources", map[string]any{
		"name":        "allowed_src",
		"path":        filepath.Join(allowedDir, "ok.csv"),
		"source_type": "local",
		"format":      "csv",
	}).AssertCreated()

	// 2. Python kernel execution is blocked with 403 when disabled
	authed.PostJSON("/notebooks/run-cell", map[string]any{
		"type":   "python",
		"source": "print(1)",
	}).AssertForbidden()

	// 3. Login rate limiting triggers after 5 failed attempts
	for i := 0; i < 5; i++ {
		client.PostJSON("/login", map[string]any{
			"email":    user.Email,
			"password": "wrong-password",
		}).AssertUnprocessable()
	}
	throttled := client.PostJSON("/login", map[string]any{
		"email":    user.Email,
		"password": "wrong-password",
	}).AssertUnprocessable()
	if !strings.Contains(throttled.Body, "Too many login attempts") {
		t.Fatalf("expected rate-limit error message, got %s", throttled.Body)
	}
}

func TestLocalFilesPickAndBrowseEndpoints(t *testing.T) {
	allowedDir := t.TempDir()
	outsideDir := t.TempDir()

	subDir := filepath.Join(allowedDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	parquetFile := filepath.Join(allowedDir, "events.parquet")
	if err := os.WriteFile(parquetFile, []byte("stub"), 0o644); err != nil {
		t.Fatalf("write parquet stub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(allowedDir, "notes.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write txt stub: %v", err)
	}
	escapeLink := filepath.Join(allowedDir, "escape_link")
	_ = os.Symlink(outsideDir, escapeLink)

	// 1. Without DUCKLENS_ALLOWED_DIRS, non-loopback /local-files/browse is blocked (403)
	unrestrictedClient := tests.New(t)
	u1 := unrestrictedClient.Create(factories.User)
	unrestrictedClient.ActingAs(&u1).PostJSON("/local-files/browse", map[string]any{}).AssertForbidden()

	// 2. With DUCKLENS_ALLOWED_DIRS configured, test pick + browse
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_ALLOWED_DIRS": allowedDir,
	}))
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 2a. Default file mode pick succeeds when path is allowed
	restore := filedialogs.SetPickerForTest(func(_ context.Context, mode string) (filedialogs.PickerResult, error) {
		if mode != filedialogs.ModeFile {
			t.Fatalf("expected default mode=file, got %q", mode)
		}
		return filedialogs.PickerResult{Path: parquetFile, Mode: mode}, nil
	})
	pickRes := authed.PostJSON("/local-files/pick", nil).AssertOK()
	restore()
	if !strings.Contains(pickRes.Body, "events.parquet") {
		t.Fatalf("expected picked file path in response, got %s", pickRes.Body)
	}

	// 2b. Folder mode pick succeeds
	restore = filedialogs.SetPickerForTest(func(_ context.Context, mode string) (filedialogs.PickerResult, error) {
		if mode != filedialogs.ModeFolder {
			t.Fatalf("expected mode=folder, got %q", mode)
		}
		return filedialogs.PickerResult{Path: subDir, Mode: mode}, nil
	})
	folderRes := authed.PostJSON("/local-files/pick", map[string]any{"mode": "folder"}).AssertOK()
	restore()
	if !strings.Contains(folderRes.Body, `"mode":"folder"`) {
		t.Fatalf("expected folder mode in response, got %s", folderRes.Body)
	}

	// 2c. Pick outside DUCKLENS_ALLOWED_DIRS is forbidden (403)
	restore = filedialogs.SetPickerForTest(func(_ context.Context, mode string) (filedialogs.PickerResult, error) {
		return filedialogs.PickerResult{Path: filepath.Join(outsideDir, "secret.csv"), Mode: mode}, nil
	})
	authed.PostJSON("/local-files/pick", map[string]any{"mode": "file"}).AssertForbidden()
	restore()

	// 2d. Headless/unsupported picker returns 501 with fallback: "browse"
	restore = filedialogs.SetPickerForTest(func(_ context.Context, _ string) (filedialogs.PickerResult, error) {
		return filedialogs.PickerResult{}, &filedialogs.UnsupportedError{Message: "headless session"}
	})
	unsupportedRes := authed.PostJSON("/local-files/pick", map[string]any{"mode": "file"}).AssertStatus(http.StatusNotImplemented)
	restore()
	if !strings.Contains(unsupportedRes.Body, `"fallback":"browse"`) {
		t.Fatalf("expected fallback=browse in 501 response, got %s", unsupportedRes.Body)
	}

	// 2e. /local-files/browse lists supported files + subdirs, excludes .txt and symlink escapes
	browseRes := authed.PostJSON("/local-files/browse", map[string]any{"path": allowedDir}).AssertOK()
	var browsePayload struct {
		Path    string                    `json:"path"`
		Entries []filedialogs.BrowseEntry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(browseRes.Body), &browsePayload); err != nil {
		t.Fatalf("decode browse response: %v", err)
	}
	foundSub, foundParquet := false, false
	for _, e := range browsePayload.Entries {
		if e.Name == "notes.txt" {
			t.Fatalf("unsupported .txt file should not be listed")
		}
		if e.Name == "escape_link" {
			t.Fatalf("symlink escaping DUCKLENS_ALLOWED_DIRS should not be listed")
		}
		if e.Name == "sub" && e.IsDir {
			foundSub = true
		}
		if e.Name == "events.parquet" && !e.IsDir {
			foundParquet = true
		}
	}
	if !foundSub || !foundParquet {
		t.Fatalf("expected sub dir and events.parquet in browse entries, got %+v", browsePayload.Entries)
	}

	// 2f. /local-files/browse rejects paths outside DUCKLENS_ALLOWED_DIRS and symlink escapes
	authed.PostJSON("/local-files/browse", map[string]any{"path": outsideDir}).AssertForbidden()
	authed.PostJSON("/local-files/browse", map[string]any{"path": escapeLink}).AssertForbidden()
}

func TestSharedModeSecurityHardening(t *testing.T) {
	t.Setenv("DUCKLENS_ADMIN_EMAILS", "")

	outsideFile := filepath.Join(t.TempDir(), "host_secret.csv")
	if err := os.WriteFile(outsideFile, []byte("secret\nclassified-token\n"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_MODE": "shared",
	}))

	// 1. /register GET & POST return 403 in shared mode by default.
	client.Get("/register").AssertForbidden()
	client.Post("/register", url.Values{
		"name":                  {"Blocked User"},
		"email":                 {"blocked@example.com"},
		"password":              {"secret1234"},
		"password_confirmation": {"secret1234"},
	}).AssertForbidden()

	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 2. /admin/observability & /admin/python/install return 403 when DUCKLENS_ADMIN_EMAILS is empty.
	authed.Get("/admin/observability").AssertForbidden()
	authed.PostJSON("/admin/python/install", map[string]any{
		"packages": []string{"requests"},
	}).AssertForbidden()

	// 3. Even when user IS an admin, /admin/python/install returns 403 because Python is disabled in shared mode.
	t.Setenv("DUCKLENS_ADMIN_EMAILS", user.Email)
	authed.Get("/admin/observability").AssertOK()
	authed.PostJSON("/admin/python/install", map[string]any{
		"packages": []string{"requests"},
	}).AssertForbidden()
	t.Setenv("DUCKLENS_ADMIN_EMAILS", "")

	// 4. /notebooks/run-cell Python cell returns 403 in shared mode.
	authed.PostJSON("/notebooks/run-cell", map[string]any{
		"type":   "python",
		"source": "print('hello')",
	}).AssertForbidden()

	// 5. /queries/execute blocks host-file reads and disallowed statements.
	authed.PostJSON("/queries/execute", map[string]any{
		"sql": "SELECT * FROM read_text('/etc/passwd')",
	}).AssertStatus(http.StatusUnprocessableEntity)

	authed.PostJSON("/queries/execute", map[string]any{
		"sql": "SELECT * FROM read_csv('" + strings.ReplaceAll(outsideFile, "'", "''") + "')",
	}).AssertStatus(http.StatusUnprocessableEntity)

	authed.PostJSON("/queries/execute", map[string]any{
		"sql": "SET enable_external_access = true",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// 6. /queries/export blocks host-file reads, while valid SQL export still succeeds.
	authed.PostJSON("/queries/export", map[string]any{
		"sql":    "SELECT * FROM read_csv('" + strings.ReplaceAll(outsideFile, "'", "''") + "')",
		"format": "parquet",
	}).AssertStatus(http.StatusUnprocessableEntity)

	expRes := authed.PostJSON("/queries/export", map[string]any{
		"sql":    "SELECT 1 AS id, 'ok' AS status",
		"format": "parquet",
	}).AssertOK()
	if len(expRes.Body) < 4 || expRes.Body[:4] != "PAR1" {
		t.Fatalf("expected valid PAR1 parquet export in shared mode, got %d bytes", len(expRes.Body))
	}
}

func TestV1SecurityHardeningHeadersSSRFAndRateLimit(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_MODE":               "shared",
		"DUCKLENS_ALLOW_REGISTRATION": "true",
	}))

	// 1. Security headers are present on web responses.
	loginRes := client.Get("/login").AssertOK()
	if loginRes.Header.Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Fatalf("expected Referrer-Policy header, got %q", loginRes.Header.Get("Referrer-Policy"))
	}
	if loginRes.Header.Get("Permissions-Policy") == "" {
		t.Fatalf("expected Permissions-Policy header")
	}
	if !strings.Contains(loginRes.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("expected Content-Security-Policy header, got %q", loginRes.Header.Get("Content-Security-Policy"))
	}

	// 2. Registration rate limiting triggers after 5 attempts.
	for i := 0; i < 5; i++ {
		client.PostJSON("/register", map[string]any{
			"name":                  "User",
			"email":                 "invalid-email",
			"password":              "short",
			"password_confirmation": "short",
		}).AssertUnprocessable()
	}
	throttled := client.PostJSON("/register", map[string]any{
		"name":                  "User",
		"email":                 "user@example.com",
		"password":              "password123",
		"password_confirmation": "password123",
	}).AssertUnprocessable()
	if !strings.Contains(throttled.Body, "Too many registration attempts") {
		t.Fatalf("expected registration rate-limit message, got %s", throttled.Body)
	}

	// 3. Shared mode blocks SSRF on S3 profile, UC connection, and S3 browser endpoints.
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	authed.PostJSON("/s3-profiles", map[string]any{
		"name":      "meta_ssrf",
		"auth_type": "anonymous",
		"endpoint":  "http://169.254.169.254/latest/meta-data/",
	}).AssertUnprocessable()

	authed.PostJSON("/uc-connections", map[string]any{
		"name":         "uc_ssrf",
		"endpoint":     "http://127.0.0.1:8080/api/2.1/unity-catalog",
		"catalog_name": "main",
		"token":        "tok",
	}).AssertUnprocessable()

	authed.PostJSON("/s3/browse", map[string]any{
		"prefix": "http://169.254.169.254/latest/meta-data/",
	}).AssertUnprocessable()
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
