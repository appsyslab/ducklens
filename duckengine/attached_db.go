package duckengine

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// AttachedDBTableInfo describes a table or view inside an attached DuckDB or
// SQLite database source.
type AttachedDBTableInfo struct {
	Schema   string       `json:"schema"`
	Name     string       `json:"name"`
	Type     string       `json:"type"`
	RowCount *int64       `json:"row_count,omitempty"`
	Columns  []ColumnInfo `json:"columns"`
}

func buildAttachDBSQL(src SourceSpec) string {
	pathLit := quoteLiteral(strings.TrimSpace(src.Path))
	alias := quoteIdent(src.Name)
	format := strings.ToLower(strings.TrimSpace(src.Format))
	readOnly := src.Options.IsReadOnly()

	opts := make([]string, 0, 2)
	if format == "sqlite" {
		opts = append(opts, "TYPE SQLITE")
	}
	if readOnly {
		opts = append(opts, "READ_ONLY")
	}
	if len(opts) == 0 {
		return fmt.Sprintf("ATTACH %s AS %s", pathLit, alias)
	}
	return fmt.Sprintf("ATTACH %s AS %s (%s)", pathLit, alias, strings.Join(opts, ", "))
}

func validateAttachedDBSource(src SourceSpec) error {
	if !IsAttachedDBFormat(src.Format) {
		return fmt.Errorf("source %q is not an attached DuckDB or SQLite database", src.Name)
	}
	if !IsValidIdentifier(src.Name) {
		return fmt.Errorf("invalid database alias %q", src.Name)
	}
	if IsReservedSourceName(src.Name) {
		return fmt.Errorf("database alias %q is reserved for the active workspace catalog", src.Name)
	}
	if strings.TrimSpace(src.Path) == "" {
		return fmt.Errorf("database path is required")
	}
	return nil
}

func (e *Engine) openAttachedDBSession(ctx context.Context, src SourceSpec) (*sql.Conn, func(), error) {
	if err := validateAttachedDBSource(src); err != nil {
		return nil, nil, err
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, nil, fmt.Errorf("opening duckdb: %w", err)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("acquiring duckdb connection: %w", err)
	}

	cleanup := func() {
		_ = conn.Close()
		_ = db.Close()
	}

	e.applyResourceGuardrails(ctx, conn)

	if strings.EqualFold(strings.TrimSpace(src.Format), "sqlite") {
		if err := e.ensureExtension(ctx, conn, "sqlite"); err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("loading DuckDB sqlite extension: %w", err)
		}
	}

	stmt := buildAttachDBSQL(src)
	if _, err := conn.ExecContext(ctx, stmt); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("attaching %s database %q: %w", strings.ToLower(strings.TrimSpace(src.Format)), src.Name, err)
	}

	return conn, cleanup, nil
}

func queryAttachedDBTablesOnConn(ctx context.Context, conn *sql.Conn, alias string) ([]AttachedDBTableInfo, error) {
	type tableKey struct {
		schema string
		name   string
	}

	byKey := make(map[tableKey]*AttachedDBTableInfo)
	order := make([]tableKey, 0)
	dbLit := quoteLiteral(alias)

	// 1. Tables in the attached catalog.
	tRows, err := conn.QueryContext(ctx, fmt.Sprintf(`
		SELECT schema_name, table_name, estimated_size
		FROM duckdb_tables()
		WHERE database_name = %s
		  AND temporary = false
		  AND internal = false
		ORDER BY schema_name, table_name
	`, dbLit))
	if err == nil {
		for tRows.Next() {
			var schemaName, tableName string
			var estSize sql.NullInt64
			if scanErr := tRows.Scan(&schemaName, &tableName, &estSize); scanErr != nil {
				_ = tRows.Close()
				return nil, fmt.Errorf("scanning attached database table row: %w", scanErr)
			}
			var rowCount *int64
			if estSize.Valid {
				v := estSize.Int64
				rowCount = &v
			}
			k := tableKey{schema: schemaName, name: tableName}
			byKey[k] = &AttachedDBTableInfo{
				Schema:   schemaName,
				Name:     tableName,
				Type:     "TABLE",
				RowCount: rowCount,
				Columns:  make([]ColumnInfo, 0),
			}
			order = append(order, k)
		}
		if rowsErr := tRows.Err(); rowsErr != nil {
			_ = tRows.Close()
			return nil, fmt.Errorf("iterating attached database tables: %w", rowsErr)
		}
		_ = tRows.Close()
	}

	// 2. Views in the attached catalog.
	vRows, err := conn.QueryContext(ctx, fmt.Sprintf(`
		SELECT schema_name, view_name
		FROM duckdb_views()
		WHERE database_name = %s
		  AND temporary = false
		  AND internal = false
		ORDER BY schema_name, view_name
	`, dbLit))
	if err == nil {
		for vRows.Next() {
			var schemaName, viewName string
			if scanErr := vRows.Scan(&schemaName, &viewName); scanErr != nil {
				_ = vRows.Close()
				return nil, fmt.Errorf("scanning attached database view row: %w", scanErr)
			}
			k := tableKey{schema: schemaName, name: viewName}
			if _, exists := byKey[k]; exists {
				continue
			}
			byKey[k] = &AttachedDBTableInfo{
				Schema:   schemaName,
				Name:     viewName,
				Type:     "VIEW",
				RowCount: nil,
				Columns:  make([]ColumnInfo, 0),
			}
			order = append(order, k)
		}
		if rowsErr := vRows.Err(); rowsErr != nil {
			_ = vRows.Close()
			return nil, fmt.Errorf("iterating attached database views: %w", rowsErr)
		}
		_ = vRows.Close()
	}

	// Fallback to information_schema.tables if duckdb_tables()/duckdb_views() returned nothing.
	if len(order) == 0 {
		iRows, iErr := conn.QueryContext(ctx, fmt.Sprintf(`
			SELECT table_schema, table_name, table_type
			FROM information_schema.tables
			WHERE table_catalog = %s
			ORDER BY table_schema, table_name
		`, dbLit))
		if iErr == nil {
			for iRows.Next() {
				var schemaName, tableName, tableType string
				if scanErr := iRows.Scan(&schemaName, &tableName, &tableType); scanErr != nil {
					_ = iRows.Close()
					return nil, fmt.Errorf("scanning information_schema table row: %w", scanErr)
				}
				normType := "TABLE"
				if strings.Contains(strings.ToUpper(tableType), "VIEW") {
					normType = "VIEW"
				}
				k := tableKey{schema: schemaName, name: tableName}
				if _, exists := byKey[k]; exists {
					continue
				}
				byKey[k] = &AttachedDBTableInfo{
					Schema:   schemaName,
					Name:     tableName,
					Type:     normType,
					RowCount: nil,
					Columns:  make([]ColumnInfo, 0),
				}
				order = append(order, k)
			}
			_ = iRows.Close()
		}
	}

	if len(order) == 0 {
		return []AttachedDBTableInfo{}, nil
	}

	// 3. Columns in the attached catalog.
	cRows, err := conn.QueryContext(ctx, fmt.Sprintf(`
		SELECT schema_name, table_name, column_name, data_type
		FROM duckdb_columns()
		WHERE database_name = %s
		  AND internal = false
		ORDER BY schema_name, table_name, column_index
	`, dbLit))
	if err == nil {
		for cRows.Next() {
			var schemaName, tableName, colName, dataType string
			if scanErr := cRows.Scan(&schemaName, &tableName, &colName, &dataType); scanErr != nil {
				_ = cRows.Close()
				return nil, fmt.Errorf("scanning attached database column row: %w", scanErr)
			}
			k := tableKey{schema: schemaName, name: tableName}
			if entry, ok := byKey[k]; ok {
				entry.Columns = append(entry.Columns, ColumnInfo{
					Name: colName,
					Type: dataType,
				})
			}
		}
		_ = cRows.Close()
	}

	result := make([]AttachedDBTableInfo, 0, len(order))
	for _, k := range order {
		result = append(result, *byKey[k])
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Schema != result[j].Schema {
			return result[i].Schema < result[j].Schema
		}
		return result[i].Name < result[j].Name
	})

	return result, nil
}

// ListAttachedDBTables inspects an attached DuckDB or SQLite database and returns
// its tables, views, and columns.
func (e *Engine) ListAttachedDBTables(ctx context.Context, src SourceSpec) ([]AttachedDBTableInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	conn, closeFn, err := e.openAttachedDBSession(ctx, src)
	if err != nil {
		return nil, err
	}
	defer closeFn()

	return queryAttachedDBTablesOnConn(ctx, conn, src.Name)
}

// SampleAttachedDBTable returns a paginated sample of rows from a table or view
// inside an attached DuckDB or SQLite database.
func (e *Engine) SampleAttachedDBTable(ctx context.Context, src SourceSpec, schemaName, tableName string, limit, offset int) (*QueryResult, error) {
	if err := validateAttachedDBSource(src); err != nil {
		return nil, err
	}
	schema, err := normalizeWorkspaceSchema(schemaName)
	if err != nil {
		return nil, err
	}
	table, err := validateWorkspaceIdent("table", tableName)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	query := fmt.Sprintf(
		`SELECT * FROM %s.%s.%s LIMIT %d OFFSET %d`,
		quoteIdent(src.Name),
		quoteIdent(schema),
		quoteIdent(table),
		limit,
		offset,
	)
	return e.ExecuteSQL(ctx, query, SessionContext{Sources: []SourceSpec{src}}, limit)
}

// SummarizeAttachedDBTable profiles a table or view inside an attached DuckDB
// or SQLite database using SUMMARIZE.
func (e *Engine) SummarizeAttachedDBTable(ctx context.Context, src SourceSpec, schemaName, tableName string, samplePercent int) (*SummaryResult, error) {
	if err := validateAttachedDBSource(src); err != nil {
		return nil, err
	}
	schema, err := normalizeWorkspaceSchema(schemaName)
	if err != nil {
		return nil, err
	}
	table, err := validateWorkspaceIdent("table", tableName)
	if err != nil {
		return nil, err
	}

	base := fmt.Sprintf(
		`SELECT * FROM %s.%s.%s`,
		quoteIdent(src.Name),
		quoteIdent(schema),
		quoteIdent(table),
	)
	return e.runSummarize(ctx, base, SessionContext{Sources: []SourceSpec{src}}, samplePercent, false)
}
