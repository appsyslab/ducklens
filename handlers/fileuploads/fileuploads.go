package fileuploads

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
)

const maxUploadedFileBytes = 256 << 20 // 256 MB per uploaded file

var nonIdentRe = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

type UploadFileForm struct {
	File        *web.Upload `json:"file"`
	WorkspaceID *int64      `json:"workspace_id"`
	Name        string      `json:"name"`
	Format      string      `json:"format"`
}

// Store accepts a single dropped/uploaded data file (.parquet, .csv, .tsv,
// .csv.gz, .json, .ndjson, .jsonl, .json.gz, .xlsx, .duckdb, .db, .sqlite,
// .sqlite3), saves it under the user's private upload directory, and registers
// it as a local DataSource in the requested workspace.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Bind[UploadFileForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.File == nil {
		return web.JSON(map[string]any{"error": "Please select a file to upload."}).WithStatus(http.StatusUnprocessableEntity)
	}

	baseName := filepath.Base(strings.ReplaceAll(form.File.Name, "\\", "/"))
	format, ok := detectSupportedFormat(baseName)
	if !ok {
		return web.JSON(map[string]any{
			"error": "Unsupported file type. Supported: .parquet, .csv, .tsv, .json, .ndjson, .jsonl, .xlsx, .duckdb, .sqlite.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	if form.WorkspaceID != nil && *form.WorkspaceID > 0 {
		owned, err := model.Query[models.Workspace]().
			Where("id", "=", *form.WorkspaceID).
			Where("user_id", "=", user.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !owned {
			return web.Abort(http.StatusNotFound)
		}
	}

	baseDir, err := filepath.Abs(filepath.Join("storage", "app", "private", "uploads", fmt.Sprintf("user_%d", user.ID), uuid.NewString()))
	if err != nil {
		return web.Fail(err)
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return web.Fail(err)
	}

	safeName := sanitizeFileName(baseName)
	destPath := filepath.Join(baseDir, safeName)
	absDest, err := filepath.Abs(destPath)
	if err != nil || !strings.HasPrefix(absDest, baseDir+string(filepath.Separator)) {
		_ = os.RemoveAll(baseDir)
		return web.JSON(map[string]any{"error": "Invalid uploaded file name."}).WithStatus(http.StatusUnprocessableEntity)
	}

	if err := copyUploadedFile(form.File.Path(), absDest); err != nil {
		_ = os.RemoveAll(baseDir)
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	rawAlias := strings.TrimSpace(form.Name)
	if rawAlias == "" {
		rawAlias = baseName
	}
	alias, err := uniqueSourceAlias(r, user.ID, rawAlias)
	if err != nil {
		_ = os.RemoveAll(baseDir)
		return web.Fail(err)
	}

	optionsJSON := "{}"
	if duckengine.IsAttachedDBFormat(format) {
		optionsJSON = `{"read_only":true}`
	}

	src := models.DataSource{
		UserID:      user.ID,
		WorkspaceID: form.WorkspaceID,
		Name:        alias,
		Path:        absDest,
		SourceType:  "local",
		Format:      format,
		OptionsJSON: optionsJSON,
	}
	if err := model.Create(r, &src); err != nil {
		_ = os.RemoveAll(baseDir)
		return web.Fail(err)
	}

	return web.Created(map[string]any{
		"source":  src,
		"sources": []models.DataSource{src},
	})
}

func detectSupportedFormat(name string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasSuffix(lower, ".parquet"):
		return "parquet", true
	case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".csv.gz"), strings.HasSuffix(lower, ".tsv"):
		return "csv", true
	case strings.HasSuffix(lower, ".json"), strings.HasSuffix(lower, ".ndjson"), strings.HasSuffix(lower, ".jsonl"), strings.HasSuffix(lower, ".json.gz"):
		return "json", true
	case strings.HasSuffix(lower, ".xlsx"):
		return "xlsx", true
	case strings.HasSuffix(lower, ".duckdb"), strings.HasSuffix(lower, ".db"):
		return "duckdb", true
	case strings.HasSuffix(lower, ".sqlite"), strings.HasSuffix(lower, ".sqlite3"):
		return "sqlite", true
	default:
		return "", false
	}
}

func sanitizeFileName(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	cleaned := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, base)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "upload.dat"
	}
	return cleaned
}

func copyUploadedFile(srcPath, destPath string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("failed to read uploaded file")
	}
	defer in.Close()

	out, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("failed to save uploaded file")
	}
	defer out.Close()

	written, err := io.Copy(out, io.LimitReader(in, maxUploadedFileBytes+1))
	if err != nil {
		return fmt.Errorf("failed to write uploaded file")
	}
	if written > maxUploadedFileBytes {
		return fmt.Errorf("uploaded file exceeds 256 MB limit")
	}
	return nil
}

func uniqueSourceAlias(r *web.Request, userID int64, rawName string) (string, error) {
	base := filepath.Base(rawName)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	lowerStem := strings.ToLower(stem)
	if strings.HasSuffix(lowerStem, ".csv") || strings.HasSuffix(lowerStem, ".json") {
		if dot := strings.LastIndex(stem, "."); dot > 0 {
			stem = stem[:dot]
		}
	}

	cleaned := strings.ToLower(strings.Trim(nonIdentRe.ReplaceAllString(stem, "_"), "_"))
	if cleaned == "" {
		cleaned = "dataset"
	}
	if cleaned[0] >= '0' && cleaned[0] <= '9' {
		cleaned = "t_" + cleaned
	}
	if cleaned == "ws" {
		cleaned = "ws_db"
	}
	if len(cleaned) > 54 {
		cleaned = cleaned[:54]
	}

	candidate := cleaned
	for i := 2; i < 1000; i++ {
		exists, err := model.Query[models.DataSource]().
			Where("user_id", "=", userID).
			Where("name", "=", candidate).
			Exists(r)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s_%d", cleaned, i)
	}

	return fmt.Sprintf("%s_%s", cleaned[:min(len(cleaned), 40)], uuid.NewString()[:8]), nil
}
