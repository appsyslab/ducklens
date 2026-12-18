package duckengine

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// WorkspaceTableInfo describes a persistent table or view stored in a workspace catalog.
type WorkspaceTableInfo struct {
	Schema   string       `json:"schema"`
	Name     string       `json:"name"`
	Type     string       `json:"type"`
	RowCount *int64       `json:"row_count,omitempty"`
	Columns  []ColumnInfo `json:"columns"`
}

func normalizeWorkspaceSchema(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "main", nil
	}
	return validateWorkspaceIdent("schema", s)
}

func validateWorkspaceIdent(kind, raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%s name is required", kind)
	}
	if len(s) > 128 {
		return "", fmt.Errorf("%s name is too long (max 128 characters)", kind)
	}
	for _, r := range s {
		if r < 32 || r == 127 {
			return "", fmt.Errorf("%s name contains invalid control characters", kind)
		}
	}
	return s, nil
}

func normalizeWorkspaceTableType(raw string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "TABLE", "BASE TABLE":
		return "TABLE", nil
	case "VIEW":
		return "VIEW", nil
	default:
		return "", fmt.Errorf("invalid table type %q (expected TABLE or VIEW)", raw)
	}
}

func queryWorkspaceTablesOnConn(ctx context.Context, conn *sql.Conn) ([]WorkspaceTableInfo, error) {
	type tableKey struct {
		schema string
		name   string
	}

	byKey := make(map[tableKey]*WorkspaceTableInfo)
	order := make([]tableKey, 0)

	// 1. Persistent tables in current_database() (O(1) estimated_size, excluding temp/internal).
	tRows, err := conn.QueryContext(ctx, `
		SELECT schema_name, table_name, estimated_size
		FROM duckdb_tables()
		WHERE database_name = current_database()
		  AND temporary = false
		  AND internal = false
		ORDER BY schema_name, table_name
	`)
	if err != nil {
		return nil, fmt.Errorf("listing workspace tables: %w", err)
	}
	for tRows.Next() {
		var schemaName, tableName string
		var estSize sql.NullInt64
		if err := tRows.Scan(&schemaName, &tableName, &estSize); err != nil {
			_ = tRows.Close()
			return nil, fmt.Errorf("scanning workspace table row: %w", err)
		}
		var rowCount *int64
		if estSize.Valid {
			v := estSize.Int64
			rowCount = &v
		}
		k := tableKey{schema: schemaName, name: tableName}
		byKey[k] = &WorkspaceTableInfo{
			Schema:   schemaName,
			Name:     tableName,
			Type:     "TABLE",
			RowCount: rowCount,
			Columns:  make([]ColumnInfo, 0),
		}
		order = append(order, k)
	}
	if err := tRows.Err(); err != nil {
		_ = tRows.Close()
		return nil, fmt.Errorf("iterating workspace tables: %w", err)
	}
	_ = tRows.Close()

	// 2. Persistent views in current_database() (excluding transient TEMP VIEWs and internal views).
	vRows, err := conn.QueryContext(ctx, `
		SELECT schema_name, view_name
		FROM duckdb_views()
		WHERE database_name = current_database()
		  AND temporary = false
		  AND internal = false
		ORDER BY schema_name, view_name
	`)
	if err != nil {
		return nil, fmt.Errorf("listing workspace views: %w", err)
	}
	for vRows.Next() {
		var schemaName, viewName string
		if err := vRows.Scan(&schemaName, &viewName); err != nil {
			_ = vRows.Close()
			return nil, fmt.Errorf("scanning workspace view row: %w", err)
		}
		k := tableKey{schema: schemaName, name: viewName}
		if _, exists := byKey[k]; exists {
			continue
		}
		byKey[k] = &WorkspaceTableInfo{
			Schema:   schemaName,
			Name:     viewName,
			Type:     "VIEW",
			RowCount: nil,
			Columns:  make([]ColumnInfo, 0),
		}
		order = append(order, k)
	}
	if err := vRows.Err(); err != nil {
		_ = vRows.Close()
		return nil, fmt.Errorf("iterating workspace views: %w", err)
	}
	_ = vRows.Close()

	if len(order) == 0 {
		return []WorkspaceTableInfo{}, nil
	}

	// 3. Column definitions for persistent tables/views in current_database().
	cRows, err := conn.QueryContext(ctx, `
		SELECT schema_name, table_name, column_name, data_type
		FROM duckdb_columns()
		WHERE database_name = current_database()
		  AND internal = false
		ORDER BY schema_name, table_name, column_index
	`)
	if err != nil {
		return nil, fmt.Errorf("listing workspace columns: %w", err)
	}
	for cRows.Next() {
		var schemaName, tableName, colName, dataType string
		if err := cRows.Scan(&schemaName, &tableName, &colName, &dataType); err != nil {
			_ = cRows.Close()
			return nil, fmt.Errorf("scanning workspace column row: %w", err)
		}
		k := tableKey{schema: schemaName, name: tableName}
		if entry, ok := byKey[k]; ok {
			entry.Columns = append(entry.Columns, ColumnInfo{
				Name: colName,
				Type: dataType,
			})
		}
	}
	if err := cRows.Err(); err != nil {
		_ = cRows.Close()
		return nil, fmt.Errorf("iterating workspace columns: %w", err)
	}
	_ = cRows.Close()

	result := make([]WorkspaceTableInfo, 0, len(order))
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

// ListWorkspaceTables returns persistent tables and views in the workspace's active DuckDB catalog.
// Returns an empty slice cleanly in memory storage mode or when workspaceID <= 0.
func (e *Engine) ListWorkspaceTables(ctx context.Context, workspaceID int64) ([]WorkspaceTableInfo, error) {
	if workspaceID <= 0 || e.StorageMode() == StorageModeMemory {
		return []WorkspaceTableInfo{}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	lease, err := e.acquireSession(ctx, SessionContext{WorkspaceID: workspaceID}, sessionOpenOptions{})
	if err != nil {
		return nil, err
	}
	defer lease.release()

	tables, err := queryWorkspaceTablesOnConn(ctx, lease.conn)
	if err != nil {
		lease.taint()
		return nil, err
	}
	return tables, nil
}

// SampleWorkspaceTable returns a paginated sample of rows from a persistent workspace table or view.
func (e *Engine) SampleWorkspaceTable(ctx context.Context, workspaceID int64, schemaName, tableName string, limit, offset int) (*QueryResult, error) {
	if workspaceID <= 0 {
		return nil, fmt.Errorf("workspace ID is required")
	}
	if e.StorageMode() == StorageModeMemory {
		return nil, fmt.Errorf("workspace tables are unavailable in memory storage mode")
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

	if _, err := e.verifyWorkspaceObjectExists(ctx, workspaceID, schema, table); err != nil {
		return nil, err
	}

	query := fmt.Sprintf(
		`SELECT * FROM %s.%s LIMIT %d OFFSET %d`,
		quoteIdent(schema),
		quoteIdent(table),
		limit,
		offset,
	)
	return e.ExecuteSQL(ctx, query, SessionContext{WorkspaceID: workspaceID}, limit)
}

// SummarizeWorkspaceTable profiles a persistent workspace table or view using SUMMARIZE.
func (e *Engine) SummarizeWorkspaceTable(ctx context.Context, workspaceID int64, schemaName, tableName string, samplePercent int) (*SummaryResult, error) {
	if workspaceID <= 0 {
		return nil, fmt.Errorf("workspace ID is required")
	}
	if e.StorageMode() == StorageModeMemory {
		return nil, fmt.Errorf("workspace tables are unavailable in memory storage mode")
	}
	schema, err := normalizeWorkspaceSchema(schemaName)
	if err != nil {
		return nil, err
	}
	table, err := validateWorkspaceIdent("table", tableName)
	if err != nil {
		return nil, err
	}

	if _, err := e.verifyWorkspaceObjectExists(ctx, workspaceID, schema, table); err != nil {
		return nil, err
	}

	base := fmt.Sprintf(`SELECT * FROM %s.%s`, quoteIdent(schema), quoteIdent(table))
	return e.runSummarize(ctx, base, SessionContext{WorkspaceID: workspaceID}, samplePercent, false)
}

// DropWorkspaceTable drops a persistent TABLE or VIEW from the workspace catalog.
func (e *Engine) DropWorkspaceTable(ctx context.Context, workspaceID int64, schemaName, tableName, tableType string) error {
	if workspaceID <= 0 {
		return fmt.Errorf("workspace ID is required")
	}
	if e.StorageMode() == StorageModeMemory {
		return fmt.Errorf("workspace tables are unavailable in memory storage mode")
	}
	schema, err := normalizeWorkspaceSchema(schemaName)
	if err != nil {
		return err
	}
	table, err := validateWorkspaceIdent("table", tableName)
	if err != nil {
		return err
	}

	var normalizedType string
	if strings.TrimSpace(tableType) != "" {
		normalizedType, err = normalizeWorkspaceTableType(tableType)
		if err != nil {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	lease, err := e.acquireSession(ctx, SessionContext{WorkspaceID: workspaceID}, sessionOpenOptions{})
	if err != nil {
		return err
	}
	defer lease.release()
	conn := lease.conn

	tables, err := queryWorkspaceTablesOnConn(ctx, conn)
	if err != nil {
		lease.taint()
		return err
	}
	var found *WorkspaceTableInfo
	for i := range tables {
		if tables[i].Schema == schema && tables[i].Name == table {
			found = &tables[i]
			break
		}
	}
	if found == nil {
		return fmt.Errorf("workspace table or view %s.%s not found", schema, table)
	}
	if normalizedType == "" {
		normalizedType = found.Type
	} else if normalizedType != found.Type {
		return fmt.Errorf("%s.%s is a %s, not a %s", schema, table, found.Type, normalizedType)
	}

	var stmt string
	switch normalizedType {
	case "TABLE":
		stmt = fmt.Sprintf(`DROP TABLE IF EXISTS %s.%s`, quoteIdent(schema), quoteIdent(table))
	case "VIEW":
		stmt = fmt.Sprintf(`DROP VIEW IF EXISTS %s.%s`, quoteIdent(schema), quoteIdent(table))
	default:
		return fmt.Errorf("unsupported table type %q", normalizedType)
	}

	if _, err := conn.ExecContext(ctx, stmt); err != nil {
		lease.taint()
		return fmt.Errorf("dropping %s %s.%s: %w", strings.ToLower(normalizedType), schema, table, err)
	}
	return nil
}

func (e *Engine) verifyWorkspaceObjectExists(ctx context.Context, workspaceID int64, schema, table string) (string, error) {
	tables, err := e.ListWorkspaceTables(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	for _, t := range tables {
		if t.Schema == schema && t.Name == table {
			return t.Type, nil
		}
	}
	return "", fmt.Errorf("workspace table or view %s.%s not found", schema, table)
}
