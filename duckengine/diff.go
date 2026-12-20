package duckengine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// DiffTarget describes one side (left or right) of a data diff comparison.
type DiffTarget struct {
	Kind    string `json:"kind"` // "source" | "uc" | "workspace_table" | "sql"
	Name    string `json:"name,omitempty"`
	Catalog string `json:"catalog,omitempty"`
	Schema  string `json:"schema,omitempty"`
	Table   string `json:"table,omitempty"`
	SQL     string `json:"sql,omitempty"`
}

// DiffRequest configures a data diff run between two targets.
type DiffRequest struct {
	Left           DiffTarget `json:"left"`
	Right          DiffTarget `json:"right"`
	KeyColumns     []string   `json:"key_columns"`
	SamplePct      int        `json:"sample_pct"`
	MaxChangedRows int        `json:"max_changed_rows"`
}

// DiffSchemaChange describes a schema difference between left and right targets.
type DiffSchemaChange struct {
	Column     string `json:"column"`
	ChangeType string `json:"change_type"` // "added" | "removed" | "type_changed"
	LeftType   string `json:"left_type,omitempty"`
	RightType  string `json:"right_type,omitempty"`
}

// DiffCellSample shows a single changed cell's key and before/after values.
type DiffCellSample struct {
	Key    string `json:"key"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// DiffColumnStat summarizes per-column change frequency and sample diffs.
type DiffColumnStat struct {
	Column      string           `json:"column"`
	ChangedRows int64            `json:"changed_rows"`
	ChangedPct  float64          `json:"changed_pct"`
	Samples     []DiffCellSample `json:"samples"`
}

// DiffResult holds the full schema, row, column, and drill-down output of a data diff.
type DiffResult struct {
	LeftColumns        []ColumnInfo       `json:"left_columns"`
	RightColumns       []ColumnInfo       `json:"right_columns"`
	SchemaChanges      []DiffSchemaChange `json:"schema_changes"`
	LeftOnlyCount      int64              `json:"left_only_count"`
	RightOnlyCount     int64              `json:"right_only_count"`
	ChangedRowCount    int64              `json:"changed_row_count"`
	UnchangedRowCount  int64              `json:"unchanged_row_count"`
	TotalLeftRows      int64              `json:"total_left_rows"`
	TotalRightRows     int64              `json:"total_right_rows"`
	ColumnStats        []DiffColumnStat   `json:"column_stats"`
	ChangedRowsColumns []ColumnInfo       `json:"changed_rows_columns"`
	ChangedRows        [][]any            `json:"changed_rows"`
	SamplePct          int                `json:"sample_pct"`
	DurationMs         int64              `json:"duration_ms"`
	SourceWarnings     []SourceWarning    `json:"source_warnings,omitempty"`
}

const (
	diffLeftView  = "_ducklens_diff_left"
	diffRightView = "_ducklens_diff_right"
	diffMaxRows   = 1000
	diffSampleCap = 5
)

// RunDataDiff compares two data targets (source, workspace table, Unity Catalog table, or SQL query)
// on the specified key columns and returns schema, row, column, and sample-row diffs.
func (e *Engine) RunDataDiff(ctx context.Context, sc SessionContext, req DiffRequest) (DiffResult, error) {
	keys, err := normalizeDiffKeys(req.KeyColumns)
	if err != nil {
		return DiffResult{}, err
	}

	leftSelect, err := e.resolveDiffTargetSelect(req.Left)
	if err != nil {
		return DiffResult{}, fmt.Errorf("invalid left target: %w", err)
	}
	rightSelect, err := e.resolveDiffTargetSelect(req.Right)
	if err != nil {
		return DiffResult{}, fmt.Errorf("invalid right target: %w", err)
	}

	samplePct := normalizeDiffSamplePct(req.SamplePct)
	maxChangedRows := req.MaxChangedRows
	if maxChangedRows <= 0 {
		maxChangedRows = diffMaxRows
	}
	if maxChangedRows > 10000 {
		maxChangedRows = 10000
	}

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{})
	if err != nil {
		return DiffResult{}, err
	}
	defer lease.release()
	conn, warnings := lease.conn, lease.warnings

	start := time.Now()

	if err := createDiffRelation(ctx, conn, diffLeftView, leftSelect, samplePct); err != nil {
		lease.taint()
		return DiffResult{}, fmt.Errorf("preparing left target: %w", err)
	}
	defer func() {
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf(`DROP VIEW IF EXISTS %s`, diffLeftView)); err != nil {
			lease.taint()
		}
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, diffLeftView)); err != nil {
			lease.taint()
		}
	}()

	if err := createDiffRelation(ctx, conn, diffRightView, rightSelect, samplePct); err != nil {
		lease.taint()
		return DiffResult{}, fmt.Errorf("preparing right target: %w", err)
	}
	defer func() {
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf(`DROP VIEW IF EXISTS %s`, diffRightView)); err != nil {
			lease.taint()
		}
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, diffRightView)); err != nil {
			lease.taint()
		}
	}()

	leftCols, err := describeRelation(ctx, conn, diffLeftView)
	if err != nil {
		return DiffResult{}, fmt.Errorf("describing left target: %w", err)
	}
	rightCols, err := describeRelation(ctx, conn, diffRightView)
	if err != nil {
		return DiffResult{}, fmt.Errorf("describing right target: %w", err)
	}

	leftColMap := make(map[string]ColumnInfo, len(leftCols))
	for _, c := range leftCols {
		leftColMap[c.Name] = c
	}
	rightColMap := make(map[string]ColumnInfo, len(rightCols))
	for _, c := range rightCols {
		rightColMap[c.Name] = c
	}

	for _, k := range keys {
		if _, ok := leftColMap[k]; !ok {
			return DiffResult{}, fmt.Errorf("key column %q not found in left target", k)
		}
		if _, ok := rightColMap[k]; !ok {
			return DiffResult{}, fmt.Errorf("key column %q not found in right target", k)
		}
	}

	schemaChanges := computeSchemaDiff(leftCols, rightCols, leftColMap, rightColMap)
	commonNonKey := computeCommonNonKeyColumns(leftCols, rightColMap, keys)

	totalLeftRows, err := countRelationRows(ctx, conn, diffLeftView)
	if err != nil {
		return DiffResult{}, fmt.Errorf("counting left rows: %w", err)
	}
	totalRightRows, err := countRelationRows(ctx, conn, diffRightView)
	if err != nil {
		return DiffResult{}, fmt.Errorf("counting right rows: %w", err)
	}

	joinClause := buildKeyJoinClause("_l", "_r", keys)
	diffPred := buildRowDiffPredicate("_l", "_r", commonNonKey, leftColMap, rightColMap)

	leftOnly, rightOnly, changedCount, unchangedCount, err := queryRowDiffCounts(ctx, conn, joinClause, diffPred)
	if err != nil {
		return DiffResult{}, err
	}

	matchedCount := changedCount + unchangedCount
	colStats, err := queryColumnDiffStats(ctx, conn, keys, commonNonKey, leftColMap, rightColMap, joinClause, matchedCount)
	if err != nil {
		return DiffResult{}, err
	}

	changedCols, changedRows, err := queryChangedRows(ctx, conn, keys, commonNonKey, leftColMap, rightColMap, joinClause, diffPred, maxChangedRows)
	if err != nil {
		return DiffResult{}, err
	}

	return DiffResult{
		LeftColumns:        leftCols,
		RightColumns:       rightCols,
		SchemaChanges:      schemaChanges,
		LeftOnlyCount:      leftOnly,
		RightOnlyCount:     rightOnly,
		ChangedRowCount:    changedCount,
		UnchangedRowCount:  unchangedCount,
		TotalLeftRows:      totalLeftRows,
		TotalRightRows:     totalRightRows,
		ColumnStats:        colStats,
		ChangedRowsColumns: changedCols,
		ChangedRows:        changedRows,
		SamplePct:          samplePct,
		DurationMs:         time.Since(start).Milliseconds(),
		SourceWarnings:     warnings,
	}, nil
}

func normalizeDiffKeys(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("at least one key column is required")
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, k := range raw {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" {
			return nil, fmt.Errorf("key column name cannot be empty")
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out, nil
}

func normalizeDiffSamplePct(pct int) int {
	switch pct {
	case 1, 10, 25:
		return pct
	default:
		return 100
	}
}

func (e *Engine) resolveDiffTargetSelect(t DiffTarget) (string, error) {
	switch strings.ToLower(strings.TrimSpace(t.Kind)) {
	case "source":
		name := strings.TrimSpace(t.Name)
		if name == "" {
			return "", fmt.Errorf("source name is required")
		}
		return fmt.Sprintf(`SELECT * FROM %s`, quoteIdent(name)), nil

	case "workspace_table":
		table := strings.TrimSpace(t.Table)
		if table == "" {
			table = strings.TrimSpace(t.Name)
		}
		if table == "" {
			return "", fmt.Errorf("workspace table name is required")
		}
		schema := strings.TrimSpace(t.Schema)
		if schema != "" {
			return fmt.Sprintf(`SELECT * FROM %s.%s`, quoteIdent(schema), quoteIdent(table)), nil
		}
		return fmt.Sprintf(`SELECT * FROM %s`, quoteIdent(table)), nil

	case "uc":
		catalog := strings.TrimSpace(t.Catalog)
		schema := strings.TrimSpace(t.Schema)
		table := strings.TrimSpace(t.Table)
		if catalog == "" || schema == "" || table == "" {
			return "", fmt.Errorf("catalog, schema, and table are required for Unity Catalog target")
		}
		return fmt.Sprintf(`SELECT * FROM %s.%s.%s`, quoteIdent(catalog), quoteIdent(schema), quoteIdent(table)), nil

	case "sql":
		cleaned := strings.TrimSpace(t.SQL)
		cleaned = strings.TrimRight(cleaned, "; \t\n\r")
		if cleaned == "" {
			return "", fmt.Errorf("SQL query is required")
		}
		if e.SandboxEnabled {
			if err := ValidateUserSQL(cleaned); err != nil {
				return "", err
			}
		}
		stmts := tokenizeSQLStatements(cleaned)
		nonEmpty := 0
		for _, s := range stmts {
			if len(s) > 0 {
				nonEmpty++
			}
		}
		if nonEmpty != 1 {
			return "", fmt.Errorf("SQL target must be a single SELECT query")
		}
		return fmt.Sprintf(`SELECT * FROM (%s) AS _diff_sql`, cleaned), nil

	default:
		return "", fmt.Errorf("unsupported target kind %q", t.Kind)
	}
}

func createDiffRelation(ctx context.Context, conn *sql.Conn, viewName, selectSQL string, samplePct int) error {
	var stmt string
	if samplePct < 100 {
		// Materialize sampled rows into a temp table so all diff queries (describe, counts,
		// column stats, and drill-down rows) observe the exact same sample snapshot.
		stmt = fmt.Sprintf(`CREATE OR REPLACE TEMP TABLE %s AS SELECT * FROM (%s) AS _diff_src USING SAMPLE %d PERCENT (bernoulli)`, viewName, selectSQL, samplePct)
	} else {
		stmt = fmt.Sprintf(`CREATE OR REPLACE TEMP VIEW %s AS %s`, viewName, selectSQL)
	}
	_, err := conn.ExecContext(ctx, stmt)
	return err
}

func describeRelation(ctx context.Context, conn *sql.Conn, relName string) ([]ColumnInfo, error) {
	rows, err := conn.QueryContext(ctx, fmt.Sprintf(`DESCRIBE %s`, relName))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	colNames, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	scanDest := make([]any, len(colNames))
	scanPtrs := make([]any, len(colNames))
	for i := range scanDest {
		scanPtrs[i] = &scanDest[i]
	}

	cols := make([]ColumnInfo, 0)
	for rows.Next() {
		if err := rows.Scan(scanPtrs...); err != nil {
			return nil, err
		}
		var name, colType string
		for i, cn := range colNames {
			val := formatCellString(normalizeValue(scanDest[i]))
			switch cn {
			case "column_name":
				name = val
			case "column_type":
				colType = val
			}
		}
		if name != "" {
			cols = append(cols, ColumnInfo{Name: name, Type: colType})
		}
	}
	return cols, rows.Err()
}

func computeSchemaDiff(leftCols, rightCols []ColumnInfo, leftMap, rightMap map[string]ColumnInfo) []DiffSchemaChange {
	changes := make([]DiffSchemaChange, 0)
	for _, lc := range leftCols {
		rc, ok := rightMap[lc.Name]
		if !ok {
			changes = append(changes, DiffSchemaChange{
				Column:     lc.Name,
				ChangeType: "removed",
				LeftType:   lc.Type,
			})
			continue
		}
		if !strings.EqualFold(lc.Type, rc.Type) {
			changes = append(changes, DiffSchemaChange{
				Column:     lc.Name,
				ChangeType: "type_changed",
				LeftType:   lc.Type,
				RightType:  rc.Type,
			})
		}
	}
	for _, rc := range rightCols {
		if _, ok := leftMap[rc.Name]; !ok {
			changes = append(changes, DiffSchemaChange{
				Column:     rc.Name,
				ChangeType: "added",
				RightType:  rc.Type,
			})
		}
	}
	return changes
}

func computeCommonNonKeyColumns(leftCols []ColumnInfo, rightMap map[string]ColumnInfo, keys []string) []string {
	keySet := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		keySet[k] = struct{}{}
	}
	common := make([]string, 0)
	for _, lc := range leftCols {
		if _, isKey := keySet[lc.Name]; isKey {
			continue
		}
		if _, inRight := rightMap[lc.Name]; inRight {
			common = append(common, lc.Name)
		}
	}
	return common
}

func countRelationRows(ctx context.Context, conn *sql.Conn, relName string) (int64, error) {
	var count int64
	err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s`, relName)).Scan(&count)
	return count, err
}

func buildKeyJoinClause(leftAlias, rightAlias string, keys []string) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		qk := quoteIdent(k)
		parts[i] = fmt.Sprintf(`%s.%s = %s.%s`, leftAlias, qk, rightAlias, qk)
	}
	return strings.Join(parts, " AND ")
}

func buildColDiffExpr(leftAlias, rightAlias, col string, leftMap, rightMap map[string]ColumnInfo) string {
	qc := quoteIdent(col)
	lt := leftMap[col].Type
	rt := rightMap[col].Type
	if !strings.EqualFold(lt, rt) && !(isNumericDuckType(lt) && isNumericDuckType(rt)) {
		return fmt.Sprintf(`CAST(%s.%s AS VARCHAR) IS DISTINCT FROM CAST(%s.%s AS VARCHAR)`, leftAlias, qc, rightAlias, qc)
	}
	return fmt.Sprintf(`%s.%s IS DISTINCT FROM %s.%s`, leftAlias, qc, rightAlias, qc)
}

func buildRowDiffPredicate(leftAlias, rightAlias string, commonCols []string, leftMap, rightMap map[string]ColumnInfo) string {
	if len(commonCols) == 0 {
		return "FALSE"
	}
	parts := make([]string, len(commonCols))
	for i, c := range commonCols {
		parts[i] = buildColDiffExpr(leftAlias, rightAlias, c, leftMap, rightMap)
	}
	return strings.Join(parts, " OR ")
}

func queryRowDiffCounts(ctx context.Context, conn *sql.Conn, joinClause, diffPred string) (leftOnly, rightOnly, changed, unchanged int64, err error) {
	query := fmt.Sprintf(`
		SELECT
			COALESCE(SUM(CASE WHEN _l._present IS NOT NULL AND _r._present IS NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN _l._present IS NULL AND _r._present IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN _l._present IS NOT NULL AND _r._present IS NOT NULL AND (%s) THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN _l._present IS NOT NULL AND _r._present IS NOT NULL AND NOT (%s) THEN 1 ELSE 0 END), 0)
		FROM (SELECT 1 AS _present, * FROM %s) AS _l
		FULL OUTER JOIN (SELECT 1 AS _present, * FROM %s) AS _r
		ON %s
	`, diffPred, diffPred, diffLeftView, diffRightView, joinClause)

	err = conn.QueryRowContext(ctx, query).Scan(&leftOnly, &rightOnly, &changed, &unchanged)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("computing row diff counts: %w", err)
	}
	return leftOnly, rightOnly, changed, unchanged, nil
}

func queryColumnDiffStats(
	ctx context.Context,
	conn *sql.Conn,
	keys []string,
	commonCols []string,
	leftMap, rightMap map[string]ColumnInfo,
	joinClause string,
	matchedCount int64,
) ([]DiffColumnStat, error) {
	stats := make([]DiffColumnStat, 0, len(commonCols))
	if len(commonCols) == 0 {
		return stats, nil
	}

	sumExprs := make([]string, len(commonCols))
	for i, c := range commonCols {
		pred := buildColDiffExpr("_l", "_r", c, leftMap, rightMap)
		sumExprs[i] = fmt.Sprintf(`COALESCE(SUM(CASE WHEN %s THEN 1 ELSE 0 END), 0)`, pred)
	}

	countQuery := fmt.Sprintf(`
		SELECT %s
		FROM %s AS _l
		INNER JOIN %s AS _r
		ON %s
	`, strings.Join(sumExprs, ", "), diffLeftView, diffRightView, joinClause)

	counts := make([]int64, len(commonCols))
	ptrs := make([]any, len(commonCols))
	for i := range counts {
		ptrs[i] = &counts[i]
	}
	if err := conn.QueryRowContext(ctx, countQuery).Scan(ptrs...); err != nil {
		return nil, fmt.Errorf("computing column diff stats: %w", err)
	}

	keyExpr := buildKeyConcatExpr("_l", keys)

	for i, c := range commonCols {
		changedRows := counts[i]
		var pct float64
		if matchedCount > 0 {
			pct = float64(changedRows) / float64(matchedCount) * 100.0
		}
		samples := make([]DiffCellSample, 0)
		if changedRows > 0 {
			var sampleErr error
			samples, sampleErr = queryColumnCellSamples(ctx, conn, keyExpr, c, leftMap, rightMap, joinClause)
			if sampleErr != nil {
				return nil, sampleErr
			}
		}
		stats = append(stats, DiffColumnStat{
			Column:      c,
			ChangedRows: changedRows,
			ChangedPct:  pct,
			Samples:     samples,
		})
	}
	return stats, nil
}

func buildKeyConcatExpr(alias string, keys []string) string {
	if len(keys) == 1 {
		return fmt.Sprintf(`CAST(%s.%s AS VARCHAR)`, alias, quoteIdent(keys[0]))
	}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf(`COALESCE(CAST(%s.%s AS VARCHAR), 'NULL')`, alias, quoteIdent(k))
	}
	return fmt.Sprintf(`CONCAT_WS(' | ', %s)`, strings.Join(parts, ", "))
}

func queryColumnCellSamples(
	ctx context.Context,
	conn *sql.Conn,
	keyExpr, col string,
	leftMap, rightMap map[string]ColumnInfo,
	joinClause string,
) ([]DiffCellSample, error) {
	qc := quoteIdent(col)
	pred := buildColDiffExpr("_l", "_r", col, leftMap, rightMap)
	q := fmt.Sprintf(`
		SELECT %s, _l.%s, _r.%s
		FROM %s AS _l
		INNER JOIN %s AS _r
		ON %s
		WHERE %s
		LIMIT %d
	`, keyExpr, qc, qc, diffLeftView, diffRightView, joinClause, pred, diffSampleCap)

	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("querying column diff samples for %q: %w", col, err)
	}
	defer func() { _ = rows.Close() }()

	samples := make([]DiffCellSample, 0, diffSampleCap)
	for rows.Next() {
		var keyStr sql.NullString
		var beforeVal, afterVal any
		if err := rows.Scan(&keyStr, &beforeVal, &afterVal); err != nil {
			return nil, fmt.Errorf("scanning column sample for %q: %w", col, err)
		}
		k := ""
		if keyStr.Valid {
			k = keyStr.String
		}
		samples = append(samples, DiffCellSample{
			Key:    k,
			Before: normalizeValue(beforeVal),
			After:  normalizeValue(afterVal),
		})
	}
	return samples, rows.Err()
}

func queryChangedRows(
	ctx context.Context,
	conn *sql.Conn,
	keys []string,
	commonCols []string,
	leftMap, rightMap map[string]ColumnInfo,
	joinClause, diffPred string,
	maxRows int,
) ([]ColumnInfo, [][]any, error) {
	selectExprs := make([]string, 0, 1+len(keys)+len(commonCols)*2)
	selectExprs = append(selectExprs, `CASE WHEN _l._present IS NULL THEN 'right_only' WHEN _r._present IS NULL THEN 'left_only' ELSE 'changed' END AS "_diff_status"`)

	for _, k := range keys {
		qk := quoteIdent(k)
		selectExprs = append(selectExprs, fmt.Sprintf(`COALESCE(_l.%s, _r.%s) AS %s`, qk, qk, qk))
	}
	for _, c := range commonCols {
		qc := quoteIdent(c)
		selectExprs = append(selectExprs,
			fmt.Sprintf(`_l.%s AS %s`, qc, quoteIdent(c+" (left)")),
			fmt.Sprintf(`_r.%s AS %s`, qc, quoteIdent(c+" (right)")),
		)
	}

	q := fmt.Sprintf(`
		SELECT %s
		FROM (SELECT 1 AS _present, * FROM %s) AS _l
		FULL OUTER JOIN (SELECT 1 AS _present, * FROM %s) AS _r
		ON %s
		WHERE _l._present IS NULL OR _r._present IS NULL OR (%s)
		ORDER BY CASE WHEN _l._present IS NOT NULL AND _r._present IS NOT NULL THEN 0 WHEN _l._present IS NOT NULL THEN 1 ELSE 2 END
		LIMIT %d
	`, strings.Join(selectExprs, ", "), diffLeftView, diffRightView, joinClause, diffPred, maxRows)

	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return nil, nil, fmt.Errorf("querying changed rows: %w", err)
	}
	defer func() { _ = rows.Close() }()

	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, fmt.Errorf("reading changed row column types: %w", err)
	}

	cols := make([]ColumnInfo, len(colTypes))
	for i, ct := range colTypes {
		cols[i] = ColumnInfo{
			Name: ct.Name(),
			Type: ct.DatabaseTypeName(),
		}
	}

	resultRows := make([][]any, 0)
	scanDest := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range scanDest {
		scanPtrs[i] = &scanDest[i]
	}

	for rows.Next() {
		if err := rows.Scan(scanPtrs...); err != nil {
			return nil, nil, fmt.Errorf("scanning changed row: %w", err)
		}
		row := make([]any, len(cols))
		for i, v := range scanDest {
			row[i] = normalizeValue(v)
		}
		resultRows = append(resultRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterating changed rows: %w", err)
	}

	return cols, resultRows, nil
}
