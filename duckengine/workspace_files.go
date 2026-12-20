package duckengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// WorkspaceManifestFile is the root metadata file in a Git-native workspace folder.
	WorkspaceManifestFile = "ducklens.yaml"
	// WorkspaceSourcesFile defines dataset sources using secret-by-name references only.
	WorkspaceSourcesFile = "sources.yaml"
	// WorkspaceManifestVersion is the current supported workspace schema version.
	WorkspaceManifestVersion = 1
)

// WorkspaceDefaults stores default execution settings for a Git-native workspace.
type WorkspaceDefaults struct {
	SamplePct int    `yaml:"sample_pct,omitempty" json:"sample_pct,omitempty"`
	Timeout   string `yaml:"timeout,omitempty" json:"timeout,omitempty"`
}

// WorkspaceManifest represents ducklens.yaml at the root of a workspace directory.
type WorkspaceManifest struct {
	Version     int               `yaml:"version" json:"version"`
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description,omitempty" json:"description,omitempty"`
	Defaults    WorkspaceDefaults `yaml:"defaults,omitempty" json:"defaults,omitempty"`
}

// WorkspaceSource defines a source entry in sources.yaml.
// Credentials must never be embedded inline; use S3Profile or UCConnection names instead.
type WorkspaceSource struct {
	Name         string        `yaml:"name" json:"name"`
	Path         string        `yaml:"path,omitempty" json:"path,omitempty"`
	URI          string        `yaml:"uri,omitempty" json:"uri,omitempty"`
	Format       string        `yaml:"format,omitempty" json:"format,omitempty"`
	Options      SourceOptions `yaml:"options,omitempty" json:"options,omitempty"`
	S3Profile    string        `yaml:"s3_profile,omitempty" json:"s3_profile,omitempty"`
	UCConnection string        `yaml:"uc_connection,omitempty" json:"uc_connection,omitempty"`
}

// EffectivePath returns Path if set, otherwise URI.
func (s WorkspaceSource) EffectivePath() string {
	if p := strings.TrimSpace(s.Path); p != "" {
		return p
	}
	return strings.TrimSpace(s.URI)
}

// ToSourceSpec converts a plain-file source definition to a DuckDB SourceSpec,
// resolving relative local paths against workspaceDir.
func (s WorkspaceSource) ToSourceSpec(workspaceDir string) SourceSpec {
	p := s.EffectivePath()
	if p != "" && workspaceDir != "" && !isRemotePath(p) && !filepath.IsAbs(p) {
		p = filepath.Join(workspaceDir, p)
	}
	sourceType := "local"
	if isRemotePath(p) {
		sourceType = "remote"
	}
	return SourceSpec{
		Name:       strings.TrimSpace(s.Name),
		Path:       p,
		SourceType: sourceType,
		Format:     strings.TrimSpace(s.Format),
		Options:    s.Options,
	}
}

func isRemotePath(p string) bool {
	lower := strings.ToLower(strings.TrimSpace(p))
	for _, prefix := range []string{"s3://", "s3a://", "gs://", "gcs://", "az://", "abfs://", "abfss://", "http://", "https://", "hf://"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// QueryFrontMatter holds optional YAML front-matter parsed from queries/*.sql.
type QueryFrontMatter struct {
	Name        string       `yaml:"name,omitempty" json:"name,omitempty"`
	Description string       `yaml:"description,omitempty" json:"description,omitempty"`
	Params      []QueryParam `yaml:"params,omitempty" json:"params,omitempty"`
}

// WorkspaceQueryFile represents a SQL file in queries/*.sql.
type WorkspaceQueryFile struct {
	Filename    string           `json:"filename"`
	Path        string           `json:"path"`
	FrontMatter QueryFrontMatter `json:"front_matter"`
	SQL         string           `json:"sql"`
}

// WorkspaceNotebookFile represents a Jupyter v4 notebook in notebooks/*.ipynb.
type WorkspaceNotebookFile struct {
	Filename string          `json:"filename"`
	Path     string          `json:"path"`
	Raw      json.RawMessage `json:"raw"`
}

// WorkspaceChartFile represents a chart definition in charts/*.yaml.
type WorkspaceChartFile struct {
	Filename  string         `yaml:"-" json:"filename"`
	Path      string         `yaml:"-" json:"path"`
	Name      string         `yaml:"name" json:"name"`
	ChartType string         `yaml:"chart_type" json:"chart_type"`
	SQLFile   string         `yaml:"sql_file,omitempty" json:"sql_file,omitempty"`
	SQL       string         `yaml:"sql,omitempty" json:"sql,omitempty"`
	Params    []QueryParam   `yaml:"params,omitempty" json:"params,omitempty"`
	XColumn   string         `yaml:"x_column,omitempty" json:"x_column,omitempty"`
	YColumn   string         `yaml:"y_column,omitempty" json:"y_column,omitempty"`
	Config    map[string]any `yaml:"config,omitempty" json:"config,omitempty"`
	Layout    map[string]any `yaml:"layout,omitempty" json:"layout,omitempty"`
}

// WorkspaceContractFile represents an ODCS v3 contract file in contracts/*.yaml.
type WorkspaceContractFile struct {
	Filename string `json:"filename"`
	Path     string `json:"path"`
	Name     string `json:"name,omitempty"`
	Raw      []byte `json:"-"`
}

// WorkspaceDiffFile represents a diff definition in diffs/*.yaml.
type WorkspaceDiffFile struct {
	Filename   string     `yaml:"-" json:"filename"`
	Path       string     `yaml:"-" json:"path"`
	Name       string     `yaml:"name" json:"name"`
	Left       DiffTarget `yaml:"left" json:"left"`
	Right      DiffTarget `yaml:"right" json:"right"`
	KeyColumns []string   `yaml:"key_columns" json:"key_columns"`
	SamplePct  int        `yaml:"sample_pct,omitempty" json:"sample_pct,omitempty"`
}

// WorkspaceDir holds the full loaded state of a Git-native workspace folder.
type WorkspaceDir struct {
	Root      string                  `json:"root"`
	Manifest  WorkspaceManifest       `json:"manifest"`
	Sources   []WorkspaceSource       `json:"sources"`
	Queries   []WorkspaceQueryFile    `json:"queries"`
	Notebooks []WorkspaceNotebookFile `json:"notebooks"`
	Charts    []WorkspaceChartFile    `json:"charts"`
	Contracts []WorkspaceContractFile `json:"contracts"`
	Diffs     []WorkspaceDiffFile     `json:"diffs"`
}

// SessionContext builds a DuckDB SessionContext from the workspace's declared sources.
func (w *WorkspaceDir) SessionContext() SessionContext {
	specs := make([]SourceSpec, 0, len(w.Sources))
	for _, s := range w.Sources {
		if strings.TrimSpace(s.Name) == "" || s.EffectivePath() == "" {
			continue
		}
		specs = append(specs, s.ToSourceSpec(w.Root))
	}
	return SessionContext{
		Sources: specs,
	}
}

var forbiddenSourceSecretKeys = map[string]struct{}{
	"secret":            {},
	"access_key":        {},
	"access_key_id":     {},
	"secret_access_key": {},
	"session_token":     {},
	"password":          {},
	"token":             {},
	"api_key":           {},
}

// ValidateSourcesYAML parses sources.yaml and rejects any inline credential keys.
// It supports either a top-level YAML sequence or a mapping with a "sources:" sequence.
func ValidateSourcesYAML(raw []byte) ([]WorkspaceSource, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", WorkspaceSourcesFile, err)
	}
	if err := checkForbiddenSecretNodes(&doc, ""); err != nil {
		return nil, err
	}

	var list []WorkspaceSource
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root := doc.Content[0]
		switch root.Kind {
		case yaml.SequenceNode:
			if err := root.Decode(&list); err != nil {
				return nil, fmt.Errorf("decoding %s list: %w", WorkspaceSourcesFile, err)
			}
		case yaml.MappingNode:
			var wrapper struct {
				Sources []WorkspaceSource `yaml:"sources"`
			}
			if err := root.Decode(&wrapper); err != nil {
				return nil, fmt.Errorf("decoding %s mapping: %w", WorkspaceSourcesFile, err)
			}
			list = wrapper.Sources
		default:
			return nil, fmt.Errorf("%s must be a YAML list of sources or a mapping with a 'sources' key", WorkspaceSourcesFile)
		}
	}

	for i, s := range list {
		if strings.TrimSpace(s.Name) == "" {
			return nil, fmt.Errorf("%s[%d]: source name is required", WorkspaceSourcesFile, i)
		}
	}
	return list, nil
}

func checkForbiddenSecretNodes(node *yaml.Node, path string) error {
	if node == nil {
		return nil
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, c := range node.Content {
			if err := checkForbiddenSecretNodes(c, path); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, c := range node.Content {
			nextPath := fmt.Sprintf("%s[%d]", path, i)
			if err := checkForbiddenSecretNodes(c, nextPath); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valNode := node.Content[i+1]
			key := strings.TrimSpace(keyNode.Value)
			normKey := strings.ToLower(strings.ReplaceAll(key, "-", "_"))
			nextPath := key
			if path != "" {
				nextPath = path + "." + key
			}
			if _, forbidden := forbiddenSourceSecretKeys[normKey]; forbidden {
				return fmt.Errorf("%s contains forbidden inline credential key %q at %s (use s3_profile or uc_connection name references instead)", WorkspaceSourcesFile, key, nextPath)
			}
			if err := checkForbiddenSecretNodes(valNode, nextPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// ParseSQLFrontMatter parses optional YAML front-matter delimited by --- lines at the top of a SQL file.
func ParseSQLFrontMatter(raw []byte) (QueryFrontMatter, string, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	trimmedLeft := strings.TrimLeft(text, "\ufeff") // strip UTF-8 BOM if present
	if !strings.HasPrefix(trimmedLeft, "---\n") {
		return QueryFrontMatter{}, text, nil
	}

	rest := trimmedLeft[len("---\n"):]
	endIdx := strings.Index(rest, "\n---\n")
	closingLen := len("\n---\n")
	if endIdx < 0 {
		if strings.HasSuffix(rest, "\n---") {
			endIdx = len(rest) - len("\n---")
			closingLen = len("\n---")
		} else {
			return QueryFrontMatter{}, "", errors.New("unclosed YAML front-matter in SQL file (expected closing '---')")
		}
	}

	fmRaw := rest[:endIdx]
	body := rest[endIdx+closingLen:]
	body = strings.TrimLeft(body, "\n")

	var fm QueryFrontMatter
	if strings.TrimSpace(fmRaw) != "" {
		if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
			return QueryFrontMatter{}, "", fmt.Errorf("parsing SQL front-matter: %w", err)
		}
	}
	return fm, body, nil
}

// FormatSQLWithFrontMatter serializes a QueryFrontMatter header and SQL body back to a .sql file.
func FormatSQLWithFrontMatter(fm QueryFrontMatter, sqlBody string) ([]byte, error) {
	if strings.TrimSpace(fm.Name) == "" && strings.TrimSpace(fm.Description) == "" && len(fm.Params) == 0 {
		return []byte(sqlBody), nil
	}
	header, err := yaml.Marshal(fm)
	if err != nil {
		return nil, fmt.Errorf("marshaling SQL front-matter: %w", err)
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(header)
	buf.WriteString("---\n")
	if sqlBody != "" {
		buf.WriteString(sqlBody)
		if !strings.HasSuffix(sqlBody, "\n") {
			buf.WriteByte('\n')
		}
	}
	return buf.Bytes(), nil
}

// LoadWorkspaceDir reads and validates a Git-native DuckLens workspace directory.
func LoadWorkspaceDir(dir string) (*WorkspaceDir, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving workspace path: %w", err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return nil, fmt.Errorf("accessing workspace directory %q: %w", absDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace path %q is not a directory", absDir)
	}

	ws := &WorkspaceDir{Root: absDir}

	// ducklens.yaml (required)
	manifestPath := filepath.Join(absDir, WorkspaceManifestFile)
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", WorkspaceManifestFile, err)
	}
	if err := yaml.Unmarshal(manifestRaw, &ws.Manifest); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", WorkspaceManifestFile, err)
	}
	if ws.Manifest.Version == 0 {
		ws.Manifest.Version = WorkspaceManifestVersion
	}
	if ws.Manifest.Version != WorkspaceManifestVersion {
		return nil, fmt.Errorf("unsupported %s version %d (expected %d)", WorkspaceManifestFile, ws.Manifest.Version, WorkspaceManifestVersion)
	}

	// sources.yaml (optional)
	sourcesPath := filepath.Join(absDir, WorkspaceSourcesFile)
	if raw, err := os.ReadFile(sourcesPath); err == nil {
		sources, err := ValidateSourcesYAML(raw)
		if err != nil {
			return nil, err
		}
		ws.Sources = sources
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", WorkspaceSourcesFile, err)
	}

	// queries/*.sql
	if files, err := listMatchingFiles(filepath.Join(absDir, "queries"), ".sql"); err != nil {
		return nil, err
	} else {
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("reading query %s: %w", path, err)
			}
			fm, body, err := ParseSQLFrontMatter(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
			}
			ws.Queries = append(ws.Queries, WorkspaceQueryFile{
				Filename:    filepath.Base(path),
				Path:        path,
				FrontMatter: fm,
				SQL:         body,
			})
		}
	}

	// notebooks/*.ipynb
	if files, err := listMatchingFiles(filepath.Join(absDir, "notebooks"), ".ipynb"); err != nil {
		return nil, err
	} else {
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("reading notebook %s: %w", path, err)
			}
			if !json.Valid(raw) {
				return nil, fmt.Errorf("invalid JSON in notebook %s", filepath.Base(path))
			}
			ws.Notebooks = append(ws.Notebooks, WorkspaceNotebookFile{
				Filename: filepath.Base(path),
				Path:     path,
				Raw:      json.RawMessage(raw),
			})
		}
	}

	// charts/*.yaml / *.yml
	if files, err := listMatchingFiles(filepath.Join(absDir, "charts"), ".yaml", ".yml"); err != nil {
		return nil, err
	} else {
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("reading chart %s: %w", path, err)
			}
			var chart WorkspaceChartFile
			if err := yaml.Unmarshal(raw, &chart); err != nil {
				return nil, fmt.Errorf("parsing chart %s: %w", filepath.Base(path), err)
			}
			chart.Filename = filepath.Base(path)
			chart.Path = path
			ws.Charts = append(ws.Charts, chart)
		}
	}

	// contracts/*.yaml / *.yml
	if files, err := listMatchingFiles(filepath.Join(absDir, "contracts"), ".yaml", ".yml"); err != nil {
		return nil, err
	} else {
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("reading contract %s: %w", path, err)
			}
			var meta struct {
				Name string `yaml:"name"`
			}
			_ = yaml.Unmarshal(raw, &meta)
			ws.Contracts = append(ws.Contracts, WorkspaceContractFile{
				Filename: filepath.Base(path),
				Path:     path,
				Name:     meta.Name,
				Raw:      raw,
			})
		}
	}

	// diffs/*.yaml / *.yml
	if files, err := listMatchingFiles(filepath.Join(absDir, "diffs"), ".yaml", ".yml"); err != nil {
		return nil, err
	} else {
		for _, path := range files {
			diffSpec, err := LoadDiffYAMLFile(path)
			if err != nil {
				return nil, err
			}
			ws.Diffs = append(ws.Diffs, diffSpec)
		}
	}

	return ws, nil
}

// LoadDiffYAMLFile parses a diff YAML specification file.
func LoadDiffYAMLFile(path string) (WorkspaceDiffFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return WorkspaceDiffFile{}, fmt.Errorf("reading diff %s: %w", path, err)
	}
	var diff WorkspaceDiffFile
	if err := yaml.Unmarshal(raw, &diff); err != nil {
		return WorkspaceDiffFile{}, fmt.Errorf("parsing diff %s: %w", filepath.Base(path), err)
	}
	diff.Filename = filepath.Base(path)
	diff.Path = path
	return diff, nil
}

// SaveWorkspaceDir serializes a WorkspaceDir to plain files at dir.
// It validates sources against inline secrets before writing.
func SaveWorkspaceDir(dir string, ws *WorkspaceDir) error {
	if ws == nil {
		return errors.New("workspace is nil")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolving workspace path: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return fmt.Errorf("creating workspace directory: %w", err)
	}

	manifest := ws.Manifest
	if manifest.Version == 0 {
		manifest.Version = WorkspaceManifestVersion
	}
	manifestBytes, err := yaml.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("marshaling %s: %w", WorkspaceManifestFile, err)
	}
	if err := os.WriteFile(filepath.Join(absDir, WorkspaceManifestFile), manifestBytes, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", WorkspaceManifestFile, err)
	}

	if len(ws.Sources) > 0 {
		sourcesBytes, err := yaml.Marshal(ws.Sources)
		if err != nil {
			return fmt.Errorf("marshaling %s: %w", WorkspaceSourcesFile, err)
		}
		if _, err := ValidateSourcesYAML(sourcesBytes); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(absDir, WorkspaceSourcesFile), sourcesBytes, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", WorkspaceSourcesFile, err)
		}
	}

	if len(ws.Queries) > 0 {
		qDir := filepath.Join(absDir, "queries")
		if err := os.MkdirAll(qDir, 0o755); err != nil {
			return err
		}
		for _, q := range ws.Queries {
			data, err := FormatSQLWithFrontMatter(q.FrontMatter, q.SQL)
			if err != nil {
				return fmt.Errorf("formatting query %s: %w", q.Filename, err)
			}
			if err := os.WriteFile(filepath.Join(qDir, filepath.Base(q.Filename)), data, 0o644); err != nil {
				return err
			}
		}
	}

	if len(ws.Notebooks) > 0 {
		nbDir := filepath.Join(absDir, "notebooks")
		if err := os.MkdirAll(nbDir, 0o755); err != nil {
			return err
		}
		for _, nb := range ws.Notebooks {
			if err := os.WriteFile(filepath.Join(nbDir, filepath.Base(nb.Filename)), nb.Raw, 0o644); err != nil {
				return err
			}
		}
	}

	if len(ws.Charts) > 0 {
		cDir := filepath.Join(absDir, "charts")
		if err := os.MkdirAll(cDir, 0o755); err != nil {
			return err
		}
		for _, c := range ws.Charts {
			data, err := yaml.Marshal(c)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(cDir, filepath.Base(c.Filename)), data, 0o644); err != nil {
				return err
			}
		}
	}

	if len(ws.Contracts) > 0 {
		ctDir := filepath.Join(absDir, "contracts")
		if err := os.MkdirAll(ctDir, 0o755); err != nil {
			return err
		}
		for _, ct := range ws.Contracts {
			if err := os.WriteFile(filepath.Join(ctDir, filepath.Base(ct.Filename)), ct.Raw, 0o644); err != nil {
				return err
			}
		}
	}

	if len(ws.Diffs) > 0 {
		dDir := filepath.Join(absDir, "diffs")
		if err := os.MkdirAll(dDir, 0o755); err != nil {
			return err
		}
		for _, d := range ws.Diffs {
			data, err := yaml.Marshal(d)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dDir, filepath.Base(d.Filename)), data, 0o644); err != nil {
				return err
			}
		}
	}

	return nil
}

func listMatchingFiles(dir string, exts ...string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading directory %s: %w", dir, err)
	}
	extSet := make(map[string]struct{}, len(exts))
	for _, ext := range exts {
		extSet[strings.ToLower(ext)] = struct{}{}
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if _, ok := extSet[ext]; ok {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}
