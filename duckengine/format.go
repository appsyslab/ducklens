package duckengine

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ZipTableRoot describes a Delta Lake or Apache Iceberg table root discovered
// inside a ZIP archive. Prefix is the normalized POSIX path prefix inside the
// archive ("" when the table sits directly at the archive root).
type ZipTableRoot struct {
	Prefix string
	Format string // "delta" or "iceberg"
}

// DetectLocalFormat inspects a local path (file, directory, or glob) and
// resolves its DuckDB format ("delta", "iceberg", "parquet", "csv", "json",
// "xlsx", "duckdb", or "sqlite") along with a normalized path suitable for
// DuckDB table functions or ATTACH statements.
func DetectLocalFormat(rawPath string) (string, string, error) {
	cleaned := strings.TrimSpace(rawPath)
	if cleaned == "" {
		return "", "", fmt.Errorf("local path is required")
	}

	// Globs cannot be stat'd directly; infer format from the pattern extension.
	if strings.ContainsAny(cleaned, "*?[") {
		if fmtName, ok := formatFromExtension(cleaned); ok {
			return fmtName, cleaned, nil
		}
		return "", "", fmt.Errorf("could not auto-detect format for glob pattern %q; specify parquet, csv, or json explicitly", cleaned)
	}

	cleaned = filepath.Clean(cleaned)

	// Direct Iceberg metadata JSON file path.
	if isIcebergMetadataJSON(cleaned) {
		return "iceberg", cleaned, nil
	}

	info, err := os.Stat(cleaned)
	if err == nil && info.IsDir() {
		return detectDirectoryFormat(cleaned)
	}

	// Regular file (or path that doesn't exist yet): infer from extension.
	if fmtName, ok := formatFromExtension(cleaned); ok {
		return fmtName, cleaned, nil
	}

	if err != nil && os.IsNotExist(err) {
		return "", "", fmt.Errorf("path %q does not exist and format could not be inferred from its extension", cleaned)
	}
	return "", "", fmt.Errorf("could not auto-detect format for %q; supported formats are Delta Lake, Apache Iceberg, Parquet, CSV/TSV, JSON/NDJSON, Excel (.xlsx), DuckDB, and SQLite", cleaned)
}

func detectDirectoryFormat(dir string) (string, string, error) {
	// 1. Path pointing directly to a _delta_log directory -> normalize to parent table root.
	if filepath.Base(dir) == "_delta_log" && hasDeltaLogFiles(dir) {
		return "delta", filepath.Dir(dir), nil
	}

	// 2. Directory containing _delta_log/ with commit JSON or checkpoint files.
	deltaLogDir := filepath.Join(dir, "_delta_log")
	if isDir(deltaLogDir) && hasDeltaLogFiles(deltaLogDir) {
		return "delta", dir, nil
	}

	// 3. Directory pointing directly to Iceberg metadata/ directory.
	if filepath.Base(dir) == "metadata" {
		if normPath, ok := resolveIcebergFromMetadataDir(filepath.Dir(dir), dir); ok {
			return "iceberg", normPath, nil
		}
	}

	// 4. Directory containing Iceberg metadata/ directory.
	icebergMetaDir := filepath.Join(dir, "metadata")
	if isDir(icebergMetaDir) {
		if normPath, ok := resolveIcebergFromMetadataDir(dir, icebergMetaDir); ok {
			return "iceberg", normPath, nil
		}
	}

	// 5. Plain directory of Parquet, CSV/TSV, JSON/NDJSON, or Excel files.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", fmt.Errorf("reading directory %q: %w", dir, err)
	}

	var hasParquet, hasCSV, hasTSV, hasCSVGz, hasJSON, hasJSONL, hasNDJSON, hasJSONGz, hasXLSX bool
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		lower := strings.ToLower(entry.Name())
		switch {
		case strings.HasSuffix(lower, ".parquet"):
			hasParquet = true
		case strings.HasSuffix(lower, ".csv.gz"):
			hasCSVGz = true
		case strings.HasSuffix(lower, ".csv"):
			hasCSV = true
		case strings.HasSuffix(lower, ".tsv"):
			hasTSV = true
		case strings.HasSuffix(lower, ".metadata.json"):
			// Iceberg metadata JSON is handled above; do not misclassify as generic JSON.
		case strings.HasSuffix(lower, ".json.gz"):
			hasJSONGz = true
		case strings.HasSuffix(lower, ".jsonl"):
			hasJSONL = true
		case strings.HasSuffix(lower, ".ndjson"):
			hasNDJSON = true
		case strings.HasSuffix(lower, ".json"):
			hasJSON = true
		case strings.HasSuffix(lower, ".xlsx"):
			hasXLSX = true
		}
	}

	switch {
	case hasParquet:
		return "parquet", filepath.Join(dir, "*.parquet"), nil
	case hasCSV:
		return "csv", filepath.Join(dir, "*.csv"), nil
	case hasCSVGz:
		return "csv", filepath.Join(dir, "*.csv.gz"), nil
	case hasTSV:
		return "csv", filepath.Join(dir, "*.tsv"), nil
	case hasJSONL:
		return "json", filepath.Join(dir, "*.jsonl"), nil
	case hasNDJSON:
		return "json", filepath.Join(dir, "*.ndjson"), nil
	case hasJSON:
		return "json", filepath.Join(dir, "*.json"), nil
	case hasJSONGz:
		return "json", filepath.Join(dir, "*.json.gz"), nil
	case hasXLSX:
		return "xlsx", filepath.Join(dir, "*.xlsx"), nil
	default:
		return "", "", fmt.Errorf("directory %q does not contain a Delta Lake table (_delta_log/), Apache Iceberg table (metadata/), Parquet, CSV/TSV, JSON/NDJSON, or Excel files", dir)
	}
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func hasDeltaLogFiles(deltaLogDir string) bool {
	entries, err := os.ReadDir(deltaLogDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".checkpoint.parquet") || strings.HasSuffix(lower, ".parquet") {
			return true
		}
	}
	return false
}

// resolveIcebergFromMetadataDir returns the normalized path for DuckDB's
// iceberg_scan: the table root directory when version-hint.text exists, or
// the latest *.metadata.json file when version-hint.text is absent.
func resolveIcebergFromMetadataDir(tableRoot, metaDir string) (string, bool) {
	hintPath := filepath.Join(metaDir, "version-hint.text")
	if info, err := os.Stat(hintPath); err == nil && !info.IsDir() {
		return tableRoot, true
	}

	entries, err := os.ReadDir(metaDir)
	if err != nil {
		return "", false
	}

	type metaCandidate struct {
		path    string
		name    string
		version int
		hasVer  bool
		modTime int64
	}

	candidates := make([]metaCandidate, 0)
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !isIcebergMetadataJSON(entry.Name()) {
			continue
		}
		ver, hasVer := parseIcebergMetadataVersion(entry.Name())
		var modTime int64
		if info, err := entry.Info(); err == nil {
			modTime = info.ModTime().UnixNano()
		}
		candidates = append(candidates, metaCandidate{
			path:    filepath.Join(metaDir, entry.Name()),
			name:    entry.Name(),
			version: ver,
			hasVer:  hasVer,
			modTime: modTime,
		})
	}

	if len(candidates) == 0 {
		return "", false
	}

	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.hasVer && b.hasVer && a.version != b.version {
			return a.version > b.version
		}
		if a.hasVer != b.hasVer {
			return a.hasVer
		}
		if a.name != b.name {
			return a.name > b.name
		}
		return a.modTime > b.modTime
	})

	return candidates[0].path, true
}

func isIcebergMetadataJSON(name string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(name)), ".metadata.json")
}

// parseIcebergMetadataVersion extracts the numeric version from common Iceberg
// metadata filenames such as "v12.metadata.json" or "00005-uuid.metadata.json".
func parseIcebergMetadataVersion(filename string) (int, bool) {
	base := filepath.Base(filename)
	s := base
	if len(s) > 0 && (s[0] == 'v' || s[0] == 'V') {
		s = s[1:]
	}
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	v, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0, false
	}
	return v, true
}

func formatFromExtension(p string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(p))
	switch {
	case strings.HasSuffix(lower, ".metadata.json"):
		return "iceberg", true
	case strings.HasSuffix(lower, ".parquet"):
		return "parquet", true
	case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".tsv"), strings.HasSuffix(lower, ".csv.gz"):
		return "csv", true
	case strings.HasSuffix(lower, ".json.gz"), strings.HasSuffix(lower, ".jsonl"), strings.HasSuffix(lower, ".ndjson"), strings.HasSuffix(lower, ".json"):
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

// IsIgnoredZipEntry reports whether a ZIP entry should be ignored during
// scanning/extraction (macOS resource forks and metadata directories).
func IsIgnoredZipEntry(rawName string) bool {
	norm := normalizeZipEntryPath(rawName)
	if norm == "" {
		return true
	}
	parts := strings.Split(norm, "/")
	for _, seg := range parts {
		if seg == "__MACOSX" {
			return true
		}
	}
	base := parts[len(parts)-1]
	return strings.HasPrefix(base, "._") || base == ".DS_Store"
}

func normalizeZipEntryPath(rawName string) string {
	s := strings.ReplaceAll(strings.TrimSpace(rawName), "\\", "/")
	s = strings.TrimLeft(s, "/")
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimRight(s, "/")
	if s == "" || s == "." {
		return ""
	}
	return path.Clean(s)
}

// DetectZipTableRoots scans ZIP entry paths and identifies Delta Lake
// (<prefix>/_delta_log/...) and Apache Iceberg (<prefix>/metadata/...) table
// roots at either the archive root (Prefix == "") or nested subdirectories.
// macOS __MACOSX/ and ._* entries are ignored.
func DetectZipTableRoots(entries []string) []ZipTableRoot {
	detected := make(map[string]string) // prefix -> format

	for _, raw := range entries {
		if strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "\\") {
			continue
		}
		if IsIgnoredZipEntry(raw) {
			continue
		}
		norm := normalizeZipEntryPath(raw)
		if norm == "" {
			continue
		}

		parts := strings.Split(norm, "/")
		if len(parts) < 2 {
			continue
		}

		for i := 0; i < len(parts)-1; i++ {
			seg := parts[i]
			leaf := parts[len(parts)-1]
			lowerLeaf := strings.ToLower(leaf)

			if seg == "_delta_log" && i == len(parts)-2 {
				if strings.HasSuffix(lowerLeaf, ".json") || strings.HasSuffix(lowerLeaf, ".checkpoint.parquet") || strings.HasSuffix(lowerLeaf, ".parquet") {
					prefix := strings.Join(parts[:i], "/")
					detected[prefix] = "delta"
					break
				}
			}

			if seg == "metadata" && i == len(parts)-2 {
				if lowerLeaf == "version-hint.text" || strings.HasSuffix(lowerLeaf, ".metadata.json") {
					prefix := strings.Join(parts[:i], "/")
					if _, exists := detected[prefix]; !exists {
						detected[prefix] = "iceberg"
					}
					break
				}
			}
		}
	}

	if len(detected) == 0 {
		return nil
	}

	prefixes := make([]string, 0, len(detected))
	for p := range detected {
		prefixes = append(prefixes, p)
	}
	sort.Strings(prefixes)

	// Drop any root nested inside another already-detected table root.
	roots := make([]ZipTableRoot, 0, len(prefixes))
	for _, p := range prefixes {
		nested := false
		for _, existing := range roots {
			if existing.Prefix == "" || strings.HasPrefix(p, existing.Prefix+"/") {
				nested = true
				break
			}
		}
		if nested {
			continue
		}
		roots = append(roots, ZipTableRoot{
			Prefix: p,
			Format: detected[p],
		})
	}

	return roots
}

// IsUnderZipPrefix reports whether rawEntry falls inside the given ZIP table
// root prefix ("" matches every non-empty entry).
func IsUnderZipPrefix(rawEntry, prefix string) bool {
	norm := normalizeZipEntryPath(rawEntry)
	if norm == "" {
		return false
	}
	if prefix == "" {
		return true
	}
	return norm == prefix || strings.HasPrefix(norm, prefix+"/")
}
