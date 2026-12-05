package zipuploads

import (
	"archive/zip"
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

	"github.com/appsyslab/ducklens/models"
)

const maxExtractedBytes = 256 << 20 // 256 MB per extracted file limit

var nonIdentRe = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

type UploadZipForm struct {
	File        *web.Upload `json:"file"`
	WorkspaceID *int64      `json:"workspace_id"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Bind[UploadZipForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.File == nil {
		return web.JSON(map[string]any{"error": "Please select a .zip file to upload."}).WithStatus(http.StatusUnprocessableEntity)
	}
	if !strings.HasSuffix(strings.ToLower(form.File.Name), ".zip") {
		return web.JSON(map[string]any{"error": "Only .zip archives are supported."}).WithStatus(http.StatusUnprocessableEntity)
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

	zr, err := zip.OpenReader(form.File.Path())
	if err != nil {
		return web.JSON(map[string]any{"error": "Invalid or corrupted ZIP archive."}).WithStatus(http.StatusUnprocessableEntity)
	}
	defer zr.Close()

	baseDir, err := filepath.Abs(filepath.Join("storage", "app", "private", "uploads", fmt.Sprintf("user_%d", user.ID), uuid.NewString()))
	if err != nil {
		return web.Fail(err)
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return web.Fail(err)
	}

	created := make([]models.DataSource, 0)

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.HasPrefix(f.Name, "__MACOSX/") || strings.HasPrefix(filepath.Base(f.Name), ".") {
			continue
		}

		format, ok := detectSupportedFormat(f.Name)
		if !ok {
			continue
		}

		// Guard against zip-slip by flattening to a safe filename under baseDir...
		safeFileName := fmt.Sprintf("%03d_%s", len(created)+1, filepath.Base(f.Name))
		destPath := filepath.Join(baseDir, safeFileName)

		if err := extractSingleFile(f, destPath); err != nil {
			return web.JSON(map[string]any{"error": fmt.Sprintf("Failed extracting %s: %v", f.Name, err)}).WithStatus(http.StatusUnprocessableEntity)
		}

		alias, err := uniqueSourceAlias(r, user.ID, f.Name)
		if err != nil {
			return web.Fail(err)
		}

		src := models.DataSource{
			UserID:      user.ID,
			WorkspaceID: form.WorkspaceID,
			Name:        alias,
			Path:        destPath,
			SourceType:  "local",
			Format:      format,
			OptionsJSON: "{}",
		}
		if err := model.Create(r, &src); err != nil {
			return web.Fail(err)
		}

		created = append(created, src)
	}

	if len(created) == 0 {
		_ = os.RemoveAll(baseDir)
		return web.JSON(map[string]any{
			"error": "No .csv, .tsv, or .parquet files were found inside the ZIP archive.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.Created(map[string]any{
		"sources":         created,
		"extracted_count": len(created),
	})
}

func detectSupportedFormat(name string) (string, bool) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".parquet"):
		return "parquet", true
	case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".tsv"), strings.HasSuffix(lower, ".csv.gz"):
		return "csv", true
	default:
		return "", false
	}
}

func extractSingleFile(f *zip.File, destPath string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	written, err := io.Copy(out, io.LimitReader(rc, maxExtractedBytes+1))
	if err != nil {
		return err
	}
	if written > maxExtractedBytes {
		return fmt.Errorf("extracted file exceeds 256 MB limit")
	}
	return nil
}

func uniqueSourceAlias(r *web.Request, userID int64, rawName string) (string, error) {
	base := filepath.Base(rawName)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if strings.HasSuffix(strings.ToLower(stem), ".csv") {
		stem = stem[:len(stem)-4]
	}

	cleaned := strings.ToLower(strings.Trim(nonIdentRe.ReplaceAllString(stem, "_"), "_"))
	if cleaned == "" {
		cleaned = "dataset"
	}
	if cleaned[0] >= '0' && cleaned[0] <= '9' {
		cleaned = "t_" + cleaned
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
