package duckengine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	duckdb "github.com/duckdb/duckdb-go/v2"
	"go.laravel.com/tracing"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/appsyslab/ducklens/telemetry"
)

const (
	defaultMaxRows = 1000
	maxAllowedRows = 100000
)

var validIdentRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,63}$`)

type Options struct {
	QueryTimeout       time.Duration
	MemoryLimit        string
	TempDir            string
	MaxTempDirSize     string
	Storage            StorageBackend
	Telemetry          *telemetry.Recorder
	SandboxEnabled     bool
	AllowedDirs        []string
	SessionIdleTTL     time.Duration
	MaxPooledSessions  int
	DisableSessionPool bool
}

type Engine struct {
	QueryTimeout   time.Duration
	MemoryLimit    string
	TempDir        string
	MaxTempDirSize string
	Storage        StorageBackend
	Telemetry      *telemetry.Recorder
	SandboxEnabled bool
	AllowedDirs    []string
	mu             sync.Mutex
	cancels        map[string]context.CancelFunc
	pool           *sessionPool
}

func New(timeout time.Duration) *Engine {
	return NewWithOptions(Options{QueryTimeout: timeout})
}

func NewWithOptions(opts Options) *Engine {
	if opts.QueryTimeout <= 0 {
		opts.QueryTimeout = 45 * time.Second
	}
	storage := opts.Storage
	if storage == nil {
		storage = &MemoryStorageBackend{}
	}
	var allowedDirs []string
	if len(opts.AllowedDirs) > 0 {
		allowedDirs = make([]string, len(opts.AllowedDirs))
		copy(allowedDirs, opts.AllowedDirs)
	}
	var pool *sessionPool
	if !opts.DisableSessionPool {
		pool = newSessionPool(opts.SessionIdleTTL, opts.MaxPooledSessions)
	}
	return &Engine{
		QueryTimeout:   opts.QueryTimeout,
		MemoryLimit:    strings.TrimSpace(opts.MemoryLimit),
		TempDir:        strings.TrimSpace(opts.TempDir),
		MaxTempDirSize: strings.TrimSpace(opts.MaxTempDirSize),
		Storage:        storage,
		Telemetry:      opts.Telemetry,
		SandboxEnabled: opts.SandboxEnabled,
		AllowedDirs:    allowedDirs,
		cancels:        make(map[string]context.CancelFunc),
		pool:           pool,
	}
}

// Close stops the background session reaper and closes all pooled DuckDB sessions.
func (e *Engine) Close() error {
	if e != nil && e.pool != nil {
		e.pool.close()
	}
	return nil
}

// InvalidateWorkspace evicts any pooled DuckDB sessions associated with workspaceID.
func (e *Engine) InvalidateWorkspace(workspaceID int64) {
	if e != nil && e.pool != nil {
		e.pool.invalidateWorkspace(workspaceID)
	}
}

// PoolStats returns runtime metrics for the prepared session pool.
func (e *Engine) PoolStats() SessionPoolStats {
	if e == nil || e.pool == nil {
		return SessionPoolStats{}
	}
	return e.pool.stats()
}

func (e *Engine) beginWorkspaceMaintenance(workspaceID int64) func() {
	if e == nil || e.pool == nil {
		return func() {}
	}
	return e.pool.beginWorkspaceMaintenance(workspaceID)
}

func (e *Engine) StorageMode() string {
	if e.Storage == nil {
		return StorageModeMemory
	}
	return e.Storage.Mode()
}

func (e *Engine) StorageStats(workspaceID int64) (StorageStats, error) {
	if e.Storage == nil {
		return (&MemoryStorageBackend{}).Stats(workspaceID)
	}
	return e.Storage.Stats(workspaceID)
}

func (e *Engine) CompactWorkspace(ctx context.Context, workspaceID int64) (StorageStats, error) {
	done := e.beginWorkspaceMaintenance(workspaceID)
	defer done()
	if e.Storage == nil {
		return (&MemoryStorageBackend{}).Compact(ctx, e, workspaceID)
	}
	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()
	return e.Storage.Compact(ctx, e, workspaceID)
}

func (e *Engine) ResetWorkspace(ctx context.Context, workspaceID int64) (StorageStats, error) {
	done := e.beginWorkspaceMaintenance(workspaceID)
	defer done()
	if e.Storage == nil {
		return (&MemoryStorageBackend{}).Reset(ctx, workspaceID)
	}
	return e.Storage.Reset(ctx, workspaceID)
}

func (e *Engine) DeleteWorkspaceStorage(workspaceID int64) error {
	done := e.beginWorkspaceMaintenance(workspaceID)
	defer done()
	if e.Storage == nil {
		return nil
	}
	return e.Storage.DeleteWorkspace(workspaceID)
}

func cancelKey(userID int64, queryID string) string {
	return fmt.Sprintf("%d:%s", userID, queryID)
}

func (e *Engine) CancelQuery(userID int64, queryID string) bool {
	if queryID == "" {
		return false
	}
	key := cancelKey(userID, queryID)
	e.mu.Lock()
	cancel, ok := e.cancels[key]
	e.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

func (e *Engine) registerCancel(userID int64, queryID string, cancel context.CancelFunc) func() {
	if queryID == "" {
		return func() {}
	}
	key := cancelKey(userID, queryID)
	e.mu.Lock()
	e.cancels[key] = cancel
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.cancels, key)
		e.mu.Unlock()
	}
}

type SourceOptions struct {
	Delimiter         string `json:"delimiter,omitempty"`
	Header            *bool  `json:"header,omitempty"`
	IgnoreErrors      bool   `json:"ignore_errors,omitempty"`
	HivePartitioning  bool   `json:"hive_partitioning,omitempty"`
	UnionByName       bool   `json:"union_by_name,omitempty"`
	JSONFormat        string `json:"json_format,omitempty"`
	MaximumObjectSize int64  `json:"maximum_object_size,omitempty"`
	Sheet             string `json:"sheet,omitempty"`
	AllVarchar        bool   `json:"all_varchar,omitempty"`
	ReadOnly          *bool  `json:"read_only,omitempty"`
}

// IsReadOnly returns whether an attached database source should be mounted
// read-only. Defaults to true when ReadOnly is unset.
func (o SourceOptions) IsReadOnly() bool {
	if o.ReadOnly == nil {
		return true
	}
	return *o.ReadOnly
}

// IsAttachedDBFormat reports whether format represents an attached database
// catalog ("duckdb" or "sqlite") rather than a file/table view.
func IsAttachedDBFormat(format string) bool {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "duckdb", "sqlite":
		return true
	default:
		return false
	}
}

// IsReservedSourceName reports whether name collides with an internal catalog
// alias such as "ws" (reserved for the active workspace catalog).
func IsReservedSourceName(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "ws")
}

type SourceSpec struct {
	Name       string
	Path       string
	SourceType string
	Format     string
	Options    SourceOptions
}

type S3SecretSpec struct {
	Name            string
	AuthType        string
	Region          string
	Endpoint        string
	URLStyle        string
	AWSProfile      string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

type UCSpec struct {
	Name          string
	Endpoint      string
	CatalogName   string
	DefaultSchema string
	AWSRegion     string
	Token         string
}

type SessionContext struct {
	UserID        int64
	WorkspaceID   int64
	Sources       []SourceSpec
	Secrets       []S3SecretSpec
	UCConnections []UCSpec
}

type UCTableInfo struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Type   string `json:"type"`
}

type ColumnInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type SourceWarning struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

type QueryResult struct {
	Columns        []ColumnInfo    `json:"columns"`
	Rows           [][]any         `json:"rows"`
	RowCount       int             `json:"row_count"`
	Truncated      bool            `json:"truncated"`
	DurationMs     int64           `json:"duration_ms"`
	Profile        *QueryProfile   `json:"profile,omitempty"`
	SourceWarnings []SourceWarning `json:"source_warnings,omitempty"`
}

type HistogramBin struct {
	Label string  `json:"label"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	Count int64   `json:"count"`
}

type TopValue struct {
	Value string  `json:"value"`
	Count int64   `json:"count"`
	Pct   float64 `json:"pct"`
}

type SummaryColumn struct {
	ColumnName     string         `json:"column_name"`
	ColumnType     string         `json:"column_type"`
	Min            string         `json:"min"`
	Max            string         `json:"max"`
	ApproxUnique   string         `json:"approx_unique"`
	Avg            string         `json:"avg"`
	Std            string         `json:"std"`
	Q25            string         `json:"q25"`
	Q50            string         `json:"q50"`
	Q75            string         `json:"q75"`
	Count          string         `json:"count"`
	NullPercentage string         `json:"null_percentage"`
	Histogram      []HistogramBin `json:"histogram,omitempty"`
	TopValues      []TopValue     `json:"top_values,omitempty"`
}

type SummaryResult struct {
	Columns        []SummaryColumn `json:"columns"`
	DurationMs     int64           `json:"duration_ms"`
	SamplePercent  int             `json:"sample_percent"`
	SourceWarnings []SourceWarning `json:"source_warnings,omitempty"`
}

func IsValidIdentifier(name string) bool {
	return validIdentRe.MatchString(name)
}

func ParseOptions(raw string) SourceOptions {
	if strings.TrimSpace(raw) == "" {
		return SourceOptions{}
	}
	var opts SourceOptions
	_ = json.Unmarshal([]byte(raw), &opts)
	return opts
}

func (e *Engine) SampleSource(ctx context.Context, targetName string, sc SessionContext, limit, offset int) (*QueryResult, error) {
	if !IsValidIdentifier(targetName) {
		return nil, fmt.Errorf("invalid source name %q", targetName)
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	query := fmt.Sprintf(`SELECT * FROM "%s" LIMIT %d OFFSET %d`, targetName, limit, offset)
	return e.ExecuteSQL(ctx, query, sc, limit)
}

func (e *Engine) SummarizeSource(ctx context.Context, targetName string, sc SessionContext, samplePercent int) (*SummaryResult, error) {
	if !IsValidIdentifier(targetName) {
		return nil, fmt.Errorf("invalid source name %q", targetName)
	}

	base := fmt.Sprintf(`SELECT * FROM "%s"`, targetName)
	return e.runSummarize(ctx, base, sc, samplePercent, false)
}

func (e *Engine) SummarizeSQL(ctx context.Context, rawSQL string, sc SessionContext, samplePercent int) (*SummaryResult, error) {
	cleaned := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rawSQL), ";"))
	if cleaned == "" {
		return nil, fmt.Errorf("SQL query is required")
	}
	if e.SandboxEnabled {
		if err := ValidateUserSQL(cleaned); err != nil {
			return nil, err
		}
	}

	base := fmt.Sprintf(`SELECT * FROM (%s) AS _duck_subquery`, cleaned)
	return e.runSummarize(ctx, base, sc, samplePercent, false)
}

func (e *Engine) ListUCTables(ctx context.Context, uc UCSpec, secrets []S3SecretSpec) ([]UCTableInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	sc := SessionContext{
		Secrets:       secrets,
		UCConnections: []UCSpec{uc},
	}

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{strictUC: true})
	if err != nil {
		return nil, err
	}
	defer lease.release()
	conn := lease.conn

	query := fmt.Sprintf(
		`SELECT table_schema, table_name, table_type FROM information_schema.tables WHERE table_catalog = %s ORDER BY table_schema, table_name`,
		quoteLiteral(uc.Name),
	)
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		lease.taint()
		return nil, fmt.Errorf("listing Unity Catalog tables: %w", err)
	}
	defer rows.Close()

	tables := make([]UCTableInfo, 0)
	for rows.Next() {
		var t UCTableInfo
		if err := rows.Scan(&t.Schema, &t.Name, &t.Type); err != nil {
			lease.taint()
			return nil, fmt.Errorf("scanning UC table row: %w", err)
		}
		tables = append(tables, t)
	}
	if err := rows.Err(); err != nil {
		lease.taint()
		return nil, fmt.Errorf("iterating UC tables: %w", err)
	}

	return tables, nil
}

func (e *Engine) SampleUCTable(ctx context.Context, uc UCSpec, schemaName, tableName string, secrets []S3SecretSpec, limit, offset int) (*QueryResult, error) {
	if strings.TrimSpace(schemaName) == "" || strings.TrimSpace(tableName) == "" {
		return nil, fmt.Errorf("schema and table names are required")
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	sc := SessionContext{
		Secrets:       secrets,
		UCConnections: []UCSpec{uc},
	}

	query := fmt.Sprintf(
		`SELECT * FROM %s.%s.%s LIMIT %d OFFSET %d`,
		quoteIdent(uc.Name),
		quoteIdent(schemaName),
		quoteIdent(tableName),
		limit,
		offset,
	)
	return e.executeSQLInternal(ctx, ExecuteSQLOptions{MaxRows: limit}, query, sc, true)
}

func (e *Engine) SummarizeUCTable(ctx context.Context, uc UCSpec, schemaName, tableName string, secrets []S3SecretSpec, samplePercent int) (*SummaryResult, error) {
	if strings.TrimSpace(schemaName) == "" || strings.TrimSpace(tableName) == "" {
		return nil, fmt.Errorf("schema and table names are required")
	}

	sc := SessionContext{
		Secrets:       secrets,
		UCConnections: []UCSpec{uc},
	}

	base := fmt.Sprintf(
		`SELECT * FROM %s.%s.%s`,
		quoteIdent(uc.Name),
		quoteIdent(schemaName),
		quoteIdent(tableName),
	)
	return e.runSummarize(ctx, base, sc, samplePercent, true)
}

type ExecuteSQLOptions struct {
	QueryID string
	MaxRows int
	Profile bool
}

func (e *Engine) ExecuteSQL(ctx context.Context, rawSQL string, sc SessionContext, maxRows int) (*QueryResult, error) {
	return e.executeSQLInternal(ctx, ExecuteSQLOptions{MaxRows: maxRows}, rawSQL, sc, false)
}

func (e *Engine) ExecuteSQLWithID(ctx context.Context, queryID, rawSQL string, sc SessionContext, maxRows int) (*QueryResult, error) {
	return e.executeSQLInternal(ctx, ExecuteSQLOptions{QueryID: queryID, MaxRows: maxRows}, rawSQL, sc, false)
}

func (e *Engine) ExecuteSQLWithOptions(ctx context.Context, rawSQL string, sc SessionContext, opts ExecuteSQLOptions) (*QueryResult, error) {
	return e.executeSQLInternal(ctx, opts, rawSQL, sc, false)
}

func (e *Engine) executeSQLInternal(ctx context.Context, opts ExecuteSQLOptions, rawSQL string, sc SessionContext, strictUC bool) (*QueryResult, error) {
	cleaned := strings.TrimSpace(rawSQL)
	if cleaned == "" {
		return nil, fmt.Errorf("SQL query is required")
	}
	if e.SandboxEnabled {
		if err := ValidateUserSQL(cleaned); err != nil {
			return nil, err
		}
	}
	maxRows := opts.MaxRows
	if maxRows <= 0 || maxRows > maxAllowedRows {
		maxRows = defaultMaxRows
	}

	ctx, span := tracing.Start(ctx, "duckdb.query",
		"db.system", "duckdb",
		"duckdb.max_rows", maxRows,
		"duckdb.sources_count", len(sc.Sources),
		"duckdb.profile", opts.Profile,
	)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()
	unregister := e.registerCancel(sc.UserID, opts.QueryID, cancel)
	defer unregister()

	var profilePath string
	var extraAllowedDirs []string
	if opts.Profile {
		profileParent := e.TempDir
		if profileParent != "" {
			_ = os.MkdirAll(profileParent, 0o755)
		}
		if tmpFile, tmpErr := os.CreateTemp(profileParent, "ducklens-profile-*.json"); tmpErr == nil {
			profilePath = tmpFile.Name()
			_ = tmpFile.Close()
			defer os.Remove(profilePath)
			if profileParent == "" {
				extraAllowedDirs = append(extraAllowedDirs, filepath.Dir(profilePath))
			}
		}
	}

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{
		strictUC:         strictUC,
		profilePath:      profilePath,
		extraAllowedDirs: extraAllowedDirs,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	defer lease.release()
	conn, warnings := lease.conn, lease.warnings

	start := time.Now()
	rows, err := conn.QueryContext(ctx, cleaned)
	if err != nil {
		lease.taint()
		dur := time.Since(start).Milliseconds()
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		e.Telemetry.RecordQuery(ctx, "query", cleaned, dur, 0, err)
		return nil, fmt.Errorf("duckdb query error: %w", err)
	}

	colTypes, err := rows.ColumnTypes()
	if err != nil {
		lease.taint()
		_ = rows.Close()
		return nil, fmt.Errorf("reading column types: %w", err)
	}

	cols := make([]ColumnInfo, len(colTypes))
	for i, ct := range colTypes {
		cols[i] = ColumnInfo{
			Name: ct.Name(),
			Type: ct.DatabaseTypeName(),
		}
	}

	resultRows := make([][]any, 0, min(maxRows, 256))
	truncated := false

	scanDest := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range scanDest {
		scanPtrs[i] = &scanDest[i]
	}

	for rows.Next() {
		if len(resultRows) >= maxRows {
			truncated = true
			break
		}
		if err := rows.Scan(scanPtrs...); err != nil {
			lease.taint()
			_ = rows.Close()
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		row := make([]any, len(cols))
		for i, v := range scanDest {
			row[i] = normalizeValue(v)
		}
		resultRows = append(resultRows, row)
	}

	rowsErr := rows.Err()
	// Close rows explicitly before reading the profiling output file so DuckDB flushes it.
	_ = rows.Close()

	if rowsErr != nil {
		lease.taint()
		dur := time.Since(start).Milliseconds()
		span.RecordError(rowsErr)
		span.SetStatus(codes.Error, rowsErr.Error())
		e.Telemetry.RecordQuery(ctx, "query", cleaned, dur, len(resultRows), rowsErr)
		return nil, fmt.Errorf("iterating rows: %w", rowsErr)
	}

	dur := time.Since(start).Milliseconds()
	var profile *QueryProfile
	if profilePath != "" {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA disable_profiling")
		if rawProfile, readErr := os.ReadFile(profilePath); readErr == nil && len(rawProfile) > 0 {
			if parsed, parseErr := ParseDuckDBProfileJSON(rawProfile); parseErr == nil {
				if parsed.TotalRows == 0 && len(resultRows) > 0 {
					parsed.TotalRows = int64(len(resultRows))
				}
				profile = parsed
			}
		}
	}

	span.SetAttributes(
		attribute.Int("duckdb.row_count", len(resultRows)),
		attribute.Bool("duckdb.truncated", truncated),
		attribute.Int64("duckdb.duration_ms", dur),
		attribute.Bool("duckdb.slow", dur >= e.Telemetry.SlowQueryThresholdMs()),
	)
	e.Telemetry.RecordQuery(ctx, "query", cleaned, dur, len(resultRows), nil)

	return &QueryResult{
		Columns:        cols,
		Rows:           resultRows,
		RowCount:       len(resultRows),
		Truncated:      truncated,
		DurationMs:     dur,
		Profile:        profile,
		SourceWarnings: warnings,
	}, nil
}

func (e *Engine) ExportCSV(ctx context.Context, rawSQL string, sc SessionContext) ([]byte, error) {
	res, err := e.ExecuteSQL(ctx, rawSQL, sc, 5000)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	headers := make([]string, len(res.Columns))
	for i, col := range res.Columns {
		headers[i] = col.Name
	}
	if err := w.Write(headers); err != nil {
		return nil, err
	}

	for _, row := range res.Rows {
		record := make([]string, len(row))
		for i, val := range row {
			record[i] = formatCellString(val)
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}
	w.Flush()

	if err := w.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func (e *Engine) ExportJSON(ctx context.Context, rawSQL string, sc SessionContext) ([]byte, error) {
	res, err := e.ExecuteSQL(ctx, rawSQL, sc, 5000)
	if err != nil {
		return nil, err
	}

	records := make([]map[string]any, 0, len(res.Rows))
	for _, row := range res.Rows {
		item := make(map[string]any, len(res.Columns))
		for i, col := range res.Columns {
			item[col.Name] = row[i]
		}
		records = append(records, item)
	}

	return json.MarshalIndent(records, "", "  ")
}

func (e *Engine) ExportParquet(ctx context.Context, rawSQL string, sc SessionContext) ([]byte, error) {
	cleaned := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rawSQL), ";"))
	if cleaned == "" {
		return nil, fmt.Errorf("SQL query is required")
	}
	if e.SandboxEnabled {
		if err := ValidateUserSQL(cleaned); err != nil {
			return nil, err
		}
	}

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	tmpParent := e.TempDir
	if tmpParent != "" {
		if err := os.MkdirAll(tmpParent, 0o755); err != nil {
			return nil, fmt.Errorf("preparing export temp directory: %w", err)
		}
	}
	tmpDir, err := os.MkdirTemp(tmpParent, "duckdb-parquet-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	var extraAllowedDirs []string
	if tmpParent == "" {
		extraAllowedDirs = []string{tmpDir}
	}

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{
		extraAllowedDirs: extraAllowedDirs,
	})
	if err != nil {
		return nil, err
	}
	defer lease.release()
	conn := lease.conn

	outPath := filepath.Join(tmpDir, "export.parquet")
	stmt := fmt.Sprintf(`COPY (%s) TO %s (FORMAT PARQUET)`, cleaned, quoteLiteral(outPath))
	if _, err := conn.ExecContext(ctx, stmt); err != nil {
		lease.taint()
		return nil, fmt.Errorf("exporting parquet: %w", err)
	}

	return os.ReadFile(outPath)
}

func (e *Engine) BrowseS3(ctx context.Context, prefix string, sc SessionContext) ([]string, error) {
	pattern := strings.TrimSpace(prefix)
	if pattern == "" {
		return nil, fmt.Errorf("S3 prefix is required (e.g. s3://bucket/path/*)")
	}
	if !strings.Contains(pattern, "*") {
		if strings.HasSuffix(pattern, "/") {
			pattern += "*"
		} else {
			pattern += "/*"
		}
	}

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	// Ensure httpfs is loaded even if user hasn't saved an S3 secret yet
	sc.Sources = append(sc.Sources, SourceSpec{Name: "_s3_probe", Path: pattern, SourceType: "s3", Format: "parquet"})
	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{ephemeral: true})
	if err != nil {
		return nil, err
	}
	defer lease.release()
	conn := lease.conn

	rows, err := conn.QueryContext(ctx, fmt.Sprintf(`SELECT file FROM glob(%s) ORDER BY file LIMIT 200`, quoteLiteral(pattern)))
	if err != nil {
		lease.taint()
		return nil, fmt.Errorf("browsing S3 prefix: %w", err)
	}
	defer rows.Close()

	files := make([]string, 0)
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			lease.taint()
			return nil, err
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		lease.taint()
		return nil, err
	}
	return files, nil
}

func (e *Engine) DescribeSources(ctx context.Context, sc SessionContext) (map[string][]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{})
	if err != nil {
		return nil, err
	}
	defer lease.release()
	conn := lease.conn

	schemaMap := make(map[string][]string, len(sc.Sources))
	for _, src := range sc.Sources {
		if !IsValidIdentifier(src.Name) || IsReservedSourceName(src.Name) {
			continue
		}
		if IsAttachedDBFormat(src.Format) {
			if dbTables, dbErr := queryAttachedDBTablesOnConn(ctx, conn, src.Name); dbErr == nil {
				for _, tbl := range dbTables {
					colNames := make([]string, 0, len(tbl.Columns))
					for _, c := range tbl.Columns {
						colNames = append(colNames, c.Name)
					}
					if tbl.Schema == "" || tbl.Schema == "main" {
						schemaMap[src.Name+"."+tbl.Name] = colNames
					} else {
						schemaMap[src.Name+"."+tbl.Schema+"."+tbl.Name] = colNames
					}
				}
			}
			continue
		}
		rows, err := conn.QueryContext(ctx, fmt.Sprintf(`DESCRIBE SELECT * FROM "%s" LIMIT 0`, src.Name))
		if err != nil {
			schemaMap[src.Name] = []string{}
			continue
		}
		cols := make([]string, 0)
		colTypes, _ := rows.Columns()
		dest := make([]any, len(colTypes))
		ptrs := make([]any, len(colTypes))
		for i := range dest {
			ptrs[i] = &dest[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err == nil && len(dest) > 0 {
				cols = append(cols, formatCellString(normalizeValue(dest[0])))
			}
		}
		_ = rows.Close()
		schemaMap[src.Name] = cols
	}

	if sc.WorkspaceID > 0 && e.StorageMode() != StorageModeMemory {
		if wsTables, err := queryWorkspaceTablesOnConn(ctx, conn); err == nil {
			for _, tbl := range wsTables {
				colNames := make([]string, 0, len(tbl.Columns))
				for _, c := range tbl.Columns {
					colNames = append(colNames, c.Name)
				}
				if tbl.Schema == "main" {
					if _, exists := schemaMap[tbl.Name]; !exists {
						schemaMap[tbl.Name] = colNames
					}
				} else {
					qualified := tbl.Schema + "." + tbl.Name
					if _, exists := schemaMap[qualified]; !exists {
						schemaMap[qualified] = colNames
					}
				}
			}
		}
	}

	return schemaMap, nil
}

const (
	maxSummarizeEnrichedCols = 24
	summarizeHistogramBins   = 10
	summarizeTopKLimit       = 5
)

func (e *Engine) runSummarize(ctx context.Context, baseSelect string, sc SessionContext, samplePercent int, strictUC bool) (*SummaryResult, error) {
	if samplePercent <= 0 || samplePercent > 100 {
		samplePercent = 100
	}

	ctx, span := tracing.Start(ctx, "duckdb.summarize",
		"db.system", "duckdb",
		"duckdb.sample_percent", samplePercent,
	)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{strictUC: strictUC})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	defer lease.release()
	conn, warnings := lease.conn, lease.warnings

	start := time.Now()

	// Materialize the base/sampled relation once into a session-local temp table so SUMMARIZE
	// and per-column histogram / top-K queries reuse the same snapshot.
	const tempRel = "_ducklens_sum_src"
	var createTempStmt string
	if samplePercent < 100 {
		createTempStmt = fmt.Sprintf(`CREATE OR REPLACE TEMP TABLE %s AS %s USING SAMPLE %d PERCENT`, tempRel, baseSelect, samplePercent)
	} else {
		createTempStmt = fmt.Sprintf(`CREATE OR REPLACE TEMP TABLE %s AS %s`, tempRel, baseSelect)
	}

	materialized := false
	var stmt string
	if _, tempErr := conn.ExecContext(ctx, createTempStmt); tempErr == nil {
		materialized = true
		defer func() {
			if _, dropErr := conn.ExecContext(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, tempRel)); dropErr != nil {
				lease.taint()
			}
		}()
		stmt = fmt.Sprintf(`SUMMARIZE SELECT * FROM %s`, tempRel)
	} else {
		if samplePercent < 100 {
			stmt = fmt.Sprintf(`SUMMARIZE %s USING SAMPLE %d PERCENT`, baseSelect, samplePercent)
		} else {
			stmt = fmt.Sprintf(`SUMMARIZE %s`, baseSelect)
		}
	}

	rows, err := conn.QueryContext(ctx, stmt)
	if err != nil {
		lease.taint()
		dur := time.Since(start).Milliseconds()
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		e.Telemetry.RecordQuery(ctx, "summarize", stmt, dur, 0, err)
		return nil, fmt.Errorf("duckdb summarize error: %w", err)
	}

	colNames, err := rows.Columns()
	if err != nil {
		lease.taint()
		_ = rows.Close()
		return nil, fmt.Errorf("reading summarize columns: %w", err)
	}

	scanDest := make([]any, len(colNames))
	scanPtrs := make([]any, len(colNames))
	for i := range scanDest {
		scanPtrs[i] = &scanDest[i]
	}

	summaryCols := make([]SummaryColumn, 0)
	for rows.Next() {
		if err := rows.Scan(scanPtrs...); err != nil {
			lease.taint()
			_ = rows.Close()
			return nil, fmt.Errorf("scanning summarize row: %w", err)
		}

		rowMap := make(map[string]string, len(colNames))
		for i, name := range colNames {
			rowMap[name] = formatCellString(normalizeValue(scanDest[i]))
		}

		summaryCols = append(summaryCols, SummaryColumn{
			ColumnName:     rowMap["column_name"],
			ColumnType:     rowMap["column_type"],
			Min:            rowMap["min"],
			Max:            rowMap["max"],
			ApproxUnique:   rowMap["approx_unique"],
			Avg:            rowMap["avg"],
			Std:            rowMap["std"],
			Q25:            rowMap["q25"],
			Q50:            rowMap["q50"],
			Q75:            rowMap["q75"],
			Count:          rowMap["count"],
			NullPercentage: rowMap["null_percentage"],
		})
	}

	rowsErr := rows.Err()
	_ = rows.Close()
	if rowsErr != nil {
		lease.taint()
		dur := time.Since(start).Milliseconds()
		span.RecordError(rowsErr)
		span.SetStatus(codes.Error, rowsErr.Error())
		e.Telemetry.RecordQuery(ctx, "summarize", stmt, dur, len(summaryCols), rowsErr)
		return nil, fmt.Errorf("iterating summarize rows: %w", rowsErr)
	}

	if materialized {
		enrichSummaryColumns(ctx, conn, tempRel, summaryCols)
	}

	dur := time.Since(start).Milliseconds()
	span.SetAttributes(
		attribute.Int("duckdb.columns_profiled", len(summaryCols)),
		attribute.Int64("duckdb.duration_ms", dur),
	)
	e.Telemetry.RecordQuery(ctx, "summarize", stmt, dur, len(summaryCols), nil)

	return &SummaryResult{
		Columns:        summaryCols,
		DurationMs:     dur,
		SamplePercent:  samplePercent,
		SourceWarnings: warnings,
	}, nil
}

func enrichSummaryColumns(ctx context.Context, conn *sql.Conn, tempRel string, cols []SummaryColumn) {
	profiled := 0
	for i := range cols {
		if profiled >= maxSummarizeEnrichedCols {
			break
		}
		if ctx.Err() != nil {
			break
		}
		col := &cols[i]
		if col.ColumnName == "" || isComplexDuckType(col.ColumnType) {
			continue
		}

		totalCount, _ := strconv.ParseInt(strings.TrimSpace(col.Count), 10, 64)
		if totalCount <= 0 {
			continue
		}

		if isNumericDuckType(col.ColumnType) {
			minVal, errMin := strconv.ParseFloat(strings.TrimSpace(col.Min), 64)
			maxVal, errMax := strconv.ParseFloat(strings.TrimSpace(col.Max), 64)
			if errMin == nil && errMax == nil && !math.IsNaN(minVal) && !math.IsNaN(maxVal) && !math.IsInf(minVal, 0) && !math.IsInf(maxVal, 0) && maxVal > minVal {
				if bins := queryNumericHistogram(ctx, conn, tempRel, col.ColumnName, minVal, maxVal); len(bins) > 0 {
					col.Histogram = bins
					profiled++
				}
			}
			continue
		}

		if isCategoricalDuckType(col.ColumnType) {
			if topVals := queryTopValues(ctx, conn, tempRel, col.ColumnName, totalCount); len(topVals) > 0 {
				col.TopValues = topVals
				profiled++
			}
		}
	}
}

func isComplexDuckType(colType string) bool {
	upper := strings.ToUpper(strings.TrimSpace(colType))
	if strings.Contains(upper, "[") || strings.Contains(upper, "]") {
		return true
	}
	for _, prefix := range []string{"STRUCT", "LIST", "MAP", "ARRAY", "UNION", "BLOB", "BIT", "JSON", "GEOMETRY"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

func isNumericDuckType(colType string) bool {
	upper := strings.ToUpper(strings.TrimSpace(colType))
	for _, prefix := range []string{
		"TINYINT", "SMALLINT", "INTEGER", "INT", "BIGINT", "HUGEINT",
		"UTINYINT", "USMALLINT", "UINTEGER", "UBIGINT", "UHUGEINT",
		"FLOAT", "DOUBLE", "REAL", "DECIMAL", "NUMERIC",
	} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

func isCategoricalDuckType(colType string) bool {
	upper := strings.ToUpper(strings.TrimSpace(colType))
	for _, prefix := range []string{
		"VARCHAR", "TEXT", "STRING", "CHAR", "BOOLEAN", "BOOL",
		"ENUM", "UUID", "DATE", "TIME", "TIMESTAMP",
	} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

func queryNumericHistogram(ctx context.Context, conn *sql.Conn, tempRel, colName string, minVal, maxVal float64) []HistogramBin {
	span := maxVal - minVal
	if span <= 0 {
		return nil
	}
	qCol := quoteIdent(colName)
	query := fmt.Sprintf(
		`SELECT LEAST(%d, GREATEST(0, CAST(FLOOR((CAST(%s AS DOUBLE) - %.17g) / %.17g * %d) AS INTEGER))) AS b, COUNT(*) AS cnt FROM %s WHERE %s IS NOT NULL AND isfinite(CAST(%s AS DOUBLE)) GROUP BY b ORDER BY b`,
		summarizeHistogramBins-1,
		qCol,
		minVal,
		span,
		summarizeHistogramBins,
		tempRel,
		qCol,
		qCol,
	)

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()

	counts := make([]int64, summarizeHistogramBins)
	var total int64
	for rows.Next() {
		var bucket int
		var cnt int64
		if err := rows.Scan(&bucket, &cnt); err != nil {
			return nil
		}
		if bucket >= 0 && bucket < summarizeHistogramBins {
			counts[bucket] += cnt
			total += cnt
		}
	}
	if err := rows.Err(); err != nil || total == 0 {
		return nil
	}

	step := span / float64(summarizeHistogramBins)
	bins := make([]HistogramBin, summarizeHistogramBins)
	for i := 0; i < summarizeHistogramBins; i++ {
		low := minVal + float64(i)*step
		high := minVal + float64(i+1)*step
		if i == summarizeHistogramBins-1 {
			high = maxVal
		}
		bins[i] = HistogramBin{
			Label: fmt.Sprintf("%s–%s", formatCompactNumber(low), formatCompactNumber(high)),
			Low:   low,
			High:  high,
			Count: counts[i],
		}
	}
	return bins
}

func queryTopValues(ctx context.Context, conn *sql.Conn, tempRel, colName string, totalCount int64) []TopValue {
	qCol := quoteIdent(colName)
	query := fmt.Sprintf(
		`SELECT CAST(%s AS VARCHAR) AS val, COUNT(*) AS cnt FROM %s WHERE %s IS NOT NULL GROUP BY val ORDER BY cnt DESC, val ASC LIMIT %d`,
		qCol,
		tempRel,
		qCol,
		summarizeTopKLimit,
	)

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()

	out := make([]TopValue, 0, summarizeTopKLimit)
	for rows.Next() {
		var val string
		var cnt int64
		if err := rows.Scan(&val, &cnt); err != nil {
			return nil
		}
		pct := 0.0
		if totalCount > 0 {
			pct = math.Round((float64(cnt)/float64(totalCount))*1000) / 10
		}
		out = append(out, TopValue{
			Value: val,
			Count: cnt,
			Pct:   pct,
		})
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	return out
}

func formatCompactNumber(v float64) string {
	abs := math.Abs(v)
	switch {
	case abs >= 1e9:
		return fmt.Sprintf("%.1fB", v/1e9)
	case abs >= 1e6:
		return fmt.Sprintf("%.1fM", v/1e6)
	case abs >= 1e3:
		return fmt.Sprintf("%.1fK", v/1e3)
	case abs == math.Trunc(abs):
		return fmt.Sprintf("%.0f", v)
	default:
		return fmt.Sprintf("%.2g", v)
	}
}

func (e *Engine) applyResourceGuardrails(ctx context.Context, conn *sql.Conn) {
	if e.MemoryLimit != "" {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET memory_limit = %s", quoteLiteral(e.MemoryLimit)))
	}
	if e.TempDir != "" {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET temp_directory = %s", quoteLiteral(e.TempDir)))
	}
	if e.MaxTempDirSize != "" {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("SET max_temp_directory_size = %s", quoteLiteral(e.MaxTempDirSize)))
	}
}

type sessionOpenOptions struct {
	strictUC         bool
	profilePath      string
	extraAllowedDirs []string
	ephemeral        bool
}

func (e *Engine) acquireSession(ctx context.Context, sc SessionContext, opts sessionOpenOptions) (*sessionLease, error) {
	if e.pool == nil || sc.WorkspaceID <= 0 || opts.ephemeral || opts.profilePath != "" || len(opts.extraAllowedDirs) > 0 {
		return e.openEphemeralSession(ctx, sc, opts)
	}
	fp := e.sessionFingerprint(sc, opts.strictUC)
	return e.pool.acquire(ctx, e, sc, opts, fp)
}

func (e *Engine) openEphemeralSession(ctx context.Context, sc SessionContext, opts sessionOpenOptions) (*sessionLease, error) {
	endMaint := func() {}
	if sc.WorkspaceID > 0 && e.pool != nil {
		endMaint = e.pool.beginWorkspaceMaintenance(sc.WorkspaceID)
	}
	db, conn, warnings, rel, err := e.buildRawSession(ctx, sc, opts)
	if err != nil {
		endMaint()
		return nil, err
	}
	return &sessionLease{
		conn:     conn,
		warnings: warnings,
		done: func(_ bool) {
			_ = conn.Close()
			_ = db.Close()
			rel()
			endMaint()
		},
	}, nil
}

func (e *Engine) buildRawSession(ctx context.Context, sc SessionContext, opts sessionOpenOptions) (*sql.DB, *sql.Conn, []SourceWarning, func(), error) {
	release := func() {}
	if e.Storage != nil {
		var err error
		release, err = e.Storage.PrepareSession(sc.WorkspaceID)
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		release()
		return nil, nil, nil, nil, fmt.Errorf("opening duckdb: %w", err)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		release()
		return nil, nil, nil, nil, fmt.Errorf("acquiring duckdb connection: %w", err)
	}

	cleanup := func() {
		_ = conn.Close()
		_ = db.Close()
		release()
	}

	e.applyResourceGuardrails(ctx, conn)

	if e.Storage != nil {
		if err := e.Storage.Attach(ctx, conn, e, sc.WorkspaceID); err != nil {
			cleanup()
			return nil, nil, nil, nil, err
		}
	}

	if needsHTTPFS(sc.Sources, sc.Secrets) {
		if err := e.ensureExtension(ctx, conn, "httpfs"); err != nil {
			cleanup()
			return nil, nil, nil, nil, fmt.Errorf("loading DuckDB httpfs extension for S3: %w", err)
		}
	}

	if needsDelta(sc.Sources) {
		if err := e.ensureExtension(ctx, conn, "delta"); err != nil {
			cleanup()
			return nil, nil, nil, nil, fmt.Errorf("loading DuckDB delta extension: %w", err)
		}
	}

	if needsIceberg(sc.Sources) {
		if err := e.ensureExtension(ctx, conn, "iceberg"); err != nil {
			cleanup()
			return nil, nil, nil, nil, fmt.Errorf("loading DuckDB iceberg extension: %w", err)
		}
	}

	if needsExcel(sc.Sources) {
		if err := e.ensureExtension(ctx, conn, "excel"); err != nil {
			cleanup()
			return nil, nil, nil, nil, fmt.Errorf("loading DuckDB excel extension: %w", err)
		}
	}

	if needsSQLite(sc.Sources) {
		if err := e.ensureExtension(ctx, conn, "sqlite"); err != nil {
			cleanup()
			return nil, nil, nil, nil, fmt.Errorf("loading DuckDB sqlite extension: %w", err)
		}
	}

	for _, sec := range sc.Secrets {
		if err := applyS3Secret(ctx, conn, sec); err != nil {
			cleanup()
			return nil, nil, nil, nil, fmt.Errorf("applying S3 profile %q: %w", sec.Name, err)
		}
	}

	if len(sc.UCConnections) > 0 {
		if err := e.attachUCConnections(ctx, conn, sc.UCConnections, opts.strictUC); err != nil {
			cleanup()
			return nil, nil, nil, nil, err
		}
	}

	var warnings []SourceWarning
	recordWarning := func(name, reason string) {
		warnings = append(warnings, SourceWarning{Name: name, Error: reason})
		e.Telemetry.RecordSourceWarning(ctx, name, reason)
		if span := trace.SpanFromContext(ctx); span.IsRecording() {
			span.AddEvent("duckdb.source_warning", trace.WithAttributes(
				attribute.String("duckdb.source", name),
				attribute.String("duckdb.warning", reason),
			))
		}
	}

	for _, src := range sc.Sources {
		if !IsValidIdentifier(src.Name) {
			recordWarning(src.Name, fmt.Sprintf("invalid source identifier %q", src.Name))
			continue
		}
		if IsReservedSourceName(src.Name) {
			recordWarning(src.Name, fmt.Sprintf("source name %q is reserved for the workspace catalog", src.Name))
			continue
		}
		if IsAttachedDBFormat(src.Format) {
			stmt := buildAttachDBSQL(src)
			if _, err := conn.ExecContext(ctx, stmt); err != nil {
				recordWarning(src.Name, err.Error())
				continue
			}
			continue
		}
		stmt := buildCreateViewSQL(src)
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			recordWarning(src.Name, err.Error())
			continue
		}
	}

	if opts.profilePath != "" {
		if _, err := conn.ExecContext(ctx, "PRAGMA enable_profiling = 'json'"); err == nil {
			_, _ = conn.ExecContext(ctx, "PRAGMA profiling_mode = 'detailed'")
			_, _ = conn.ExecContext(ctx, fmt.Sprintf("PRAGMA profiling_output = %s", quoteLiteral(opts.profilePath)))
		}
	}

	if e.SandboxEnabled {
		if err := e.applySandboxLockdown(ctx, conn, sc, opts.extraAllowedDirs); err != nil {
			cleanup()
			return nil, nil, nil, nil, err
		}
	}

	return db, conn, warnings, release, nil
}

// EnsureExtension loads a DuckDB extension, installing it first if needed.
func (e *Engine) EnsureExtension(ctx context.Context, conn *sql.Conn, ext string) error {
	return e.ensureExtension(ctx, conn, ext)
}

func (e *Engine) ensureExtension(ctx context.Context, conn *sql.Conn, ext string) error {
	ctx, span := tracing.Start(ctx, "duckdb.extension.load", "duckdb.extension", ext)
	defer span.End()

	if _, err := conn.ExecContext(ctx, "LOAD "+ext); err == nil {
		return nil
	}
	if _, err := conn.ExecContext(ctx, "INSTALL "+ext+"; LOAD "+ext); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		e.Telemetry.RecordExtensionError(ctx, ext, err)
		return err
	}
	return nil
}

func (e *Engine) attachUCConnections(ctx context.Context, conn *sql.Conn, conns []UCSpec, strict bool) error {
	if err := e.ensureExtension(ctx, conn, "delta"); err != nil {
		if strict {
			return fmt.Errorf("loading DuckDB delta extension: %w", err)
		}
		return nil
	}

	ucExtType := "unity_catalog"
	if err := e.ensureExtension(ctx, conn, "unity_catalog"); err != nil {
		// Fall back to uc_catalog on DuckDB builds that use the older extension name...
		if err2 := e.ensureExtension(ctx, conn, "uc_catalog"); err2 != nil {
			if strict {
				return fmt.Errorf("loading DuckDB unity_catalog extension: %w", err)
			}
			return nil
		}
		ucExtType = "uc_catalog"
	}

	for _, uc := range conns {
		if !IsValidIdentifier(uc.Name) {
			continue
		}

		secretParts := []string{
			"TYPE " + ucExtType,
			fmt.Sprintf("TOKEN %s", quoteLiteral(uc.Token)),
			fmt.Sprintf("ENDPOINT %s", quoteLiteral(strings.TrimRight(strings.TrimSpace(uc.Endpoint), "/"))),
		}
		if strings.TrimSpace(uc.AWSRegion) != "" {
			secretParts = append(secretParts, fmt.Sprintf("AWS_REGION %s", quoteLiteral(strings.TrimSpace(uc.AWSRegion))))
		}

		secretStmt := fmt.Sprintf("CREATE OR REPLACE SECRET (%s)", strings.Join(secretParts, ", "))
		if _, err := conn.ExecContext(ctx, secretStmt); err != nil {
			if strict {
				return fmt.Errorf("configuring Unity Catalog secret for %q: %w", uc.Name, err)
			}
			continue
		}

		attachOpts := []string{"TYPE " + ucExtType}
		if strings.TrimSpace(uc.DefaultSchema) != "" {
			attachOpts = append(attachOpts, fmt.Sprintf("DEFAULT_SCHEMA %s", quoteLiteral(strings.TrimSpace(uc.DefaultSchema))))
		}
		attachStmt := fmt.Sprintf(
			"ATTACH %s AS %s (%s)",
			quoteLiteral(strings.TrimSpace(uc.CatalogName)),
			quoteIdent(uc.Name),
			strings.Join(attachOpts, ", "),
		)
		if _, err := conn.ExecContext(ctx, attachStmt); err != nil {
			if strict {
				return fmt.Errorf("attaching Unity Catalog %q (%s): %w", uc.Name, uc.CatalogName, err)
			}
			continue
		}
	}

	return nil
}

func needsHTTPFS(sources []SourceSpec, secrets []S3SecretSpec) bool {
	if len(secrets) > 0 {
		return true
	}
	for _, s := range sources {
		if s.SourceType == "s3" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(s.Path)), "s3://") {
			return true
		}
	}
	return false
}

func needsDelta(sources []SourceSpec) bool {
	for _, s := range sources {
		if strings.EqualFold(strings.TrimSpace(s.Format), "delta") {
			return true
		}
	}
	return false
}

func needsIceberg(sources []SourceSpec) bool {
	for _, s := range sources {
		if strings.EqualFold(strings.TrimSpace(s.Format), "iceberg") {
			return true
		}
	}
	return false
}

func needsExcel(sources []SourceSpec) bool {
	for _, s := range sources {
		if strings.EqualFold(strings.TrimSpace(s.Format), "xlsx") {
			return true
		}
	}
	return false
}

func needsSQLite(sources []SourceSpec) bool {
	for _, s := range sources {
		if strings.EqualFold(strings.TrimSpace(s.Format), "sqlite") {
			return true
		}
	}
	return false
}

func applyS3Secret(ctx context.Context, conn *sql.Conn, sec S3SecretSpec) error {
	secretName := sanitizeSecretName(sec.Name)
	parts := []string{"TYPE s3"}

	switch sec.AuthType {
	case "keys":
		parts = append(parts, fmt.Sprintf("KEY_ID %s", quoteLiteral(sec.AccessKeyID)))
		parts = append(parts, fmt.Sprintf("SECRET %s", quoteLiteral(sec.SecretAccessKey)))
		if sec.SessionToken != "" {
			parts = append(parts, fmt.Sprintf("SESSION_TOKEN %s", quoteLiteral(sec.SessionToken)))
		}
	case "credential_chain":
		parts = append(parts, "PROVIDER credential_chain")
		if sec.AWSProfile != "" {
			parts = append(parts, fmt.Sprintf("PROFILE %s", quoteLiteral(sec.AWSProfile)))
		}
	case "anonymous":
	}

	if sec.Region != "" {
		parts = append(parts, fmt.Sprintf("REGION %s", quoteLiteral(sec.Region)))
	}
	if sec.Endpoint != "" {
		parts = append(parts, fmt.Sprintf("ENDPOINT %s", quoteLiteral(sec.Endpoint)))
	}
	if sec.URLStyle == "path" || sec.URLStyle == "vhost" {
		parts = append(parts, fmt.Sprintf("URL_STYLE %s", quoteLiteral(sec.URLStyle)))
	}

	stmt := fmt.Sprintf("CREATE OR REPLACE SECRET %s (%s)", secretName, strings.Join(parts, ", "))
	_, err := conn.ExecContext(ctx, stmt)
	return err
}

func buildCreateViewSQL(src SourceSpec) string {
	pathLit := quoteLiteral(strings.TrimSpace(src.Path))
	var fn string

	switch strings.ToLower(strings.TrimSpace(src.Format)) {
	case "csv":
		args := []string{pathLit, "auto_detect=true"}
		if src.Options.Delimiter != "" {
			args = append(args, fmt.Sprintf("delim=%s", quoteLiteral(src.Options.Delimiter)))
		}
		if src.Options.Header != nil {
			args = append(args, fmt.Sprintf("header=%t", *src.Options.Header))
		}
		if src.Options.IgnoreErrors {
			args = append(args, "ignore_errors=true")
		}
		if src.Options.HivePartitioning {
			args = append(args, "hive_partitioning=true")
		}
		if src.Options.UnionByName {
			args = append(args, "union_by_name=true")
		}
		fn = fmt.Sprintf("read_csv(%s)", strings.Join(args, ", "))
	case "json":
		args := []string{pathLit}
		switch strings.ToLower(strings.TrimSpace(src.Options.JSONFormat)) {
		case "auto", "newline_delimited", "array", "unstructured":
			args = append(args, fmt.Sprintf("format=%s", quoteLiteral(strings.ToLower(strings.TrimSpace(src.Options.JSONFormat)))))
		}
		if src.Options.MaximumObjectSize > 0 {
			args = append(args, fmt.Sprintf("maximum_object_size=%d", src.Options.MaximumObjectSize))
		}
		if src.Options.IgnoreErrors {
			args = append(args, "ignore_errors=true")
		}
		if src.Options.HivePartitioning {
			args = append(args, "hive_partitioning=true")
		}
		if src.Options.UnionByName {
			args = append(args, "union_by_name=true")
		}
		fn = fmt.Sprintf("read_json_auto(%s)", strings.Join(args, ", "))
	case "xlsx":
		args := []string{pathLit}
		if strings.TrimSpace(src.Options.Sheet) != "" {
			args = append(args, fmt.Sprintf("sheet=%s", quoteLiteral(strings.TrimSpace(src.Options.Sheet))))
		}
		if src.Options.Header != nil {
			args = append(args, fmt.Sprintf("header=%t", *src.Options.Header))
		}
		if src.Options.AllVarchar {
			args = append(args, "all_varchar=true")
		}
		if src.Options.IgnoreErrors {
			args = append(args, "ignore_errors=true")
		}
		fn = fmt.Sprintf("read_xlsx(%s)", strings.Join(args, ", "))
	case "delta":
		fn = fmt.Sprintf("delta_scan(%s)", pathLit)
	case "iceberg":
		fn = fmt.Sprintf("iceberg_scan(%s, allow_moved_paths = true)", pathLit)
	default:
		args := []string{pathLit}
		if src.Options.HivePartitioning {
			args = append(args, "hive_partitioning=true")
		}
		if src.Options.UnionByName {
			args = append(args, "union_by_name=true")
		}
		fn = fmt.Sprintf("read_parquet(%s)", strings.Join(args, ", "))
	}

	return fmt.Sprintf(`CREATE OR REPLACE TEMP VIEW "%s" AS SELECT * FROM %s`, src.Name, fn)
}

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(strings.TrimSpace(s), `"`, `""`) + `"`
}

// QuoteLiteral returns a SQL single-quoted string literal safe for DuckDB statements.
func QuoteLiteral(s string) string {
	return quoteLiteral(s)
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func sanitizeSecretName(name string) string {
	var b strings.Builder
	b.WriteString("s3_")
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}

func formatMapKey(k any) string {
	if k == nil {
		return "null"
	}
	normalized := normalizeValue(k)
	switch key := normalized.(type) {
	case string:
		return key
	default:
		return fmt.Sprintf("%v", key)
	}
}

func normalizeValue(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case []byte:
		return string(val)
	case time.Time:
		return val.Format(time.RFC3339)
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return fmt.Sprintf("%v", val)
		}
		return val
	case float32:
		f64 := float64(val)
		if math.IsNaN(f64) || math.IsInf(f64, 0) {
			return fmt.Sprintf("%v", val)
		}
		return val
	case duckdb.Map:
		if val == nil {
			return nil
		}
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[formatMapKey(k)] = normalizeValue(item)
		}
		return out
	case map[any]any:
		if val == nil {
			return nil
		}
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[formatMapKey(k)] = normalizeValue(item)
		}
		return out
	case map[string]any:
		if val == nil {
			return nil
		}
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeValue(item)
		}
		return out
	case []any:
		if val == nil {
			return nil
		}
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeValue(item)
		}
		return out
	default:
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Map:
			if rv.IsNil() {
				return nil
			}
			out := make(map[string]any, rv.Len())
			iter := rv.MapRange()
			for iter.Next() {
				out[formatMapKey(iter.Key().Interface())] = normalizeValue(iter.Value().Interface())
			}
			return out
		case reflect.Slice:
			if rv.IsNil() {
				return nil
			}
			out := make([]any, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				out[i] = normalizeValue(rv.Index(i).Interface())
			}
			return out
		case reflect.Array:
			out := make([]any, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				out[i] = normalizeValue(rv.Index(i).Interface())
			}
			return out
		default:
			return val
		}
	}
}

func formatCellString(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case fmt.Stringer:
		return val.String()
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}
