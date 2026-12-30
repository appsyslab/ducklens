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

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
)

const (
	maxExtractedBytes      = 256 << 20 // 256 MB per extracted file limit
	maxTotalExtractedBytes = 512 << 20 // 512 MB aggregate extracted byte limit per archive
)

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

	// Pass 1: Validate archive entries (skip macOS metadata, reject symlinks and Zip-Slip paths)
	// and detect Delta Lake / Apache Iceberg table roots.
	validFiles := make([]*zip.File, 0, len(zr.File))
	validNames := make([]string, 0, len(zr.File))

	for _, f := range zr.File {
		if duckengine.IsIgnoredZipEntry(f.Name) {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			_ = os.RemoveAll(baseDir)
			return web.JSON(map[string]any{
				"error": "ZIP archive contains unsupported symbolic links.",
			}).WithStatus(http.StatusUnprocessableEntity)
		}

		trimmed := strings.TrimRight(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if trimmed != "" {
			rel, relErr := safeRelativeZipPath(trimmed)
			if relErr != nil {
				_ = os.RemoveAll(baseDir)
				return web.JSON(map[string]any{
					"error": fmt.Sprintf("ZIP archive contains unsafe path %q.", f.Name),
				}).WithStatus(http.StatusUnprocessableEntity)
			}
			if _, joinErr := safeJoinUnder(baseDir, rel); joinErr != nil {
				_ = os.RemoveAll(baseDir)
				return web.JSON(map[string]any{
					"error": fmt.Sprintf("ZIP archive contains unsafe path %q.", f.Name),
				}).WithStatus(http.StatusUnprocessableEntity)
			}
		}

		if f.FileInfo().IsDir() {
			continue
		}

		validFiles = append(validFiles, f)
		validNames = append(validNames, f.Name)
	}

	tableRoots := duckengine.DetectZipTableRoots(validNames)

	// Pass 2: Extract detected Delta/Iceberg table subtrees preserving relative layout,
	// then fall back to standalone .csv/.tsv/.csv.gz/.parquet/.json/.ndjson/.jsonl/.json.gz/.xlsx files for remaining entries.
	created := make([]models.DataSource, 0)
	consumed := make([]bool, len(validFiles))
	var totalWritten int64

	for idx, root := range tableRoots {
		tableDir := filepath.Join(baseDir, fmt.Sprintf("table_%03d", idx+1))
		if err := os.MkdirAll(tableDir, 0o755); err != nil {
			_ = os.RemoveAll(baseDir)
			return web.Fail(err)
		}

		for i, f := range validFiles {
			if consumed[i] || !duckengine.IsUnderZipPrefix(f.Name, root.Prefix) {
				continue
			}

			subPath := trimZipPrefix(f.Name, root.Prefix)
			rel, err := safeRelativeZipPath(subPath)
			if err != nil {
				_ = os.RemoveAll(baseDir)
				return web.JSON(map[string]any{
					"error": fmt.Sprintf("ZIP archive contains unsafe path %q.", f.Name),
				}).WithStatus(http.StatusUnprocessableEntity)
			}
			destPath, err := safeJoinUnder(tableDir, rel)
			if err != nil {
				_ = os.RemoveAll(baseDir)
				return web.JSON(map[string]any{
					"error": fmt.Sprintf("ZIP archive contains unsafe path %q.", f.Name),
				}).WithStatus(http.StatusUnprocessableEntity)
			}

			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				_ = os.RemoveAll(baseDir)
				return web.Fail(err)
			}
			if err := extractSingleFile(f, destPath, &totalWritten); err != nil {
				_ = os.RemoveAll(baseDir)
				return web.JSON(map[string]any{
					"error": fmt.Sprintf("Failed extracting %s: %v", f.Name, err),
				}).WithStatus(http.StatusUnprocessableEntity)
			}

			consumed[i] = true
		}

		resolvedFormat := root.Format
		resolvedPath := tableDir
		if detectedFormat, normalizedPath, detectErr := duckengine.DetectLocalFormat(tableDir); detectErr == nil {
			resolvedFormat = detectedFormat
			resolvedPath = normalizedPath
		}

		rawAlias := form.File.Name
		if root.Prefix != "" {
			rawAlias = filepath.Base(root.Prefix)
		}
		alias, err := uniqueSourceAlias(r, user.ID, rawAlias)
		if err != nil {
			_ = os.RemoveAll(baseDir)
			return web.Fail(err)
		}

		src := models.DataSource{
			UserID:      user.ID,
			WorkspaceID: form.WorkspaceID,
			Name:        alias,
			Path:        resolvedPath,
			SourceType:  "local",
			Format:      resolvedFormat,
			OptionsJSON: "{}",
		}
		if err := model.Create(r, &src); err != nil {
			_ = os.RemoveAll(baseDir)
			return web.Fail(err)
		}

		created = append(created, src)
	}

	for i, f := range validFiles {
		if consumed[i] {
			continue
		}
		if strings.HasPrefix(filepath.Base(f.Name), ".") {
			continue
		}

		format, ok := detectSupportedFormat(f.Name)
		if !ok {
			continue
		}

		safeFileName := fmt.Sprintf("%03d_%s", len(created)+1, filepath.Base(f.Name))
		destPath, err := safeJoinUnder(baseDir, safeFileName)
		if err != nil {
			_ = os.RemoveAll(baseDir)
			return web.JSON(map[string]any{
				"error": fmt.Sprintf("ZIP archive contains unsafe path %q.", f.Name),
			}).WithStatus(http.StatusUnprocessableEntity)
		}

		if err := extractSingleFile(f, destPath, &totalWritten); err != nil {
			_ = os.RemoveAll(baseDir)
			return web.JSON(map[string]any{
				"error": fmt.Sprintf("Failed extracting %s: %v", f.Name, err),
			}).WithStatus(http.StatusUnprocessableEntity)
		}

		alias, err := uniqueSourceAlias(r, user.ID, f.Name)
		if err != nil {
			_ = os.RemoveAll(baseDir)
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
			_ = os.RemoveAll(baseDir)
			return web.Fail(err)
		}

		created = append(created, src)
	}

	if len(created) == 0 {
		_ = os.RemoveAll(baseDir)
		return web.JSON(map[string]any{
			"error": "No Delta Lake tables, Apache Iceberg tables, .csv, .tsv, .parquet, .json, .ndjson, .jsonl, .json.gz, or .xlsx files were found inside the ZIP archive.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.Created(map[string]any{
		"sources":         created,
		"extracted_count": len(created),
	})
}

func detectSupportedFormat(name string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasSuffix(lower, ".parquet"):
		return "parquet", true
	case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".tsv"), strings.HasSuffix(lower, ".csv.gz"):
		return "csv", true
	case strings.HasSuffix(lower, ".json"), strings.HasSuffix(lower, ".ndjson"), strings.HasSuffix(lower, ".jsonl"), strings.HasSuffix(lower, ".json.gz"):
		return "json", true
	case strings.HasSuffix(lower, ".xlsx"):
		return "xlsx", true
	default:
		return "", false
	}
}

func safeRelativeZipPath(rawName string) (string, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(rawName), "\\", "/")
	if normalized == "" || strings.HasPrefix(normalized, "/") {
		return "", fmt.Errorf("unsafe absolute path %q", rawName)
	}
	if len(normalized) >= 2 && normalized[1] == ':' {
		return "", fmt.Errorf("unsafe drive path %q", rawName)
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", fmt.Errorf("unsafe traversal segment in %q", rawName)
		}
	}
	cleaned := filepath.Clean(filepath.FromSlash(normalized))
	if cleaned == "." || cleaned == ".." || filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe relative path %q", rawName)
	}
	return cleaned, nil
}

func safeJoinUnder(rootDir, relPath string) (string, error) {
	cleanRoot := filepath.Clean(rootDir)
	dest := filepath.Clean(filepath.Join(cleanRoot, relPath))
	rel, err := filepath.Rel(cleanRoot, dest)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path %q escapes target directory", relPath)
	}
	return dest, nil
}

func trimZipPrefix(rawName, prefix string) string {
	s := strings.ReplaceAll(strings.TrimSpace(rawName), "\\", "/")
	s = strings.TrimLeft(s, "/")
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	if prefix == "" {
		return s
	}
	return strings.TrimPrefix(s, prefix+"/")
}

func extractSingleFile(f *zip.File, destPath string, totalWritten *int64) error {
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

	remaining := int64(maxTotalExtractedBytes) - *totalWritten
	if remaining < 0 {
		remaining = 0
	}
	limit := int64(maxExtractedBytes)
	if remaining < limit {
		limit = remaining
	}

	written, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if err != nil {
		return err
	}
	if written > maxExtractedBytes {
		return fmt.Errorf("extracted file exceeds 256 MB limit")
	}
	if *totalWritten+written > maxTotalExtractedBytes {
		return fmt.Errorf("archive exceeds 512 MB total extracted size limit")
	}
	*totalWritten += written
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
