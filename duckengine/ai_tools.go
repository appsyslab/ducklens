package duckengine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	defaultAIToolMaxRows = 50
	maxAIToolRows        = 200
)

// AIToolCallRecord captures a single tool invocation made during an AI analyst turn.
type AIToolCallRecord struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Arguments  string `json:"arguments"`
	ResultJSON string `json:"result_json,omitempty"`
	Error      string `json:"error,omitempty"`
}

// AIChartSpec holds a structured chart payload compatible with the frontend ChartRenderer.
type AIChartSpec struct {
	Title     string `json:"title"`
	ChartType string `json:"chart_type"`
	XColumn   string `json:"x_column,omitempty"`
	YColumn   string `json:"y_column,omitempty"`
	DataJSON  string `json:"data_json"`
	SQL       string `json:"sql,omitempty"`
}

// AISourceDescription exposes source and table schema metadata without returning row data.
type AISourceDescription struct {
	Name    string       `json:"name"`
	Kind    string       `json:"kind"` // "source" | "workspace_table"
	Format  string       `json:"format,omitempty"`
	Columns []ColumnInfo `json:"columns,omitempty"`
}

// ValidateReadOnlySQL ensures AI-generated SQL is a single read-only query
// that also passes DuckLens sandbox statement/function checks.
func ValidateReadOnlySQL(rawSQL string) error {
	cleaned := strings.TrimSpace(rawSQL)
	if cleaned == "" {
		return fmt.Errorf("SQL query is required")
	}
	if err := ValidateUserSQL(cleaned); err != nil {
		return err
	}

	stmts := tokenizeSQLStatements(cleaned)
	nonEmpty := 0
	for _, stmt := range stmts {
		if len(stmt) == 0 {
			continue
		}
		nonEmpty++
		if nonEmpty > 1 {
			return fmt.Errorf("AI tool run_sql only allows a single read-only statement")
		}
		first := stmt[0]
		if first.quoted {
			return fmt.Errorf("AI tool run_sql requires a read-only statement")
		}
		switch first.text {
		case "SELECT", "WITH", "DESCRIBE", "SUMMARIZE", "SHOW", "EXPLAIN", "TABLE", "VALUES":
		default:
			return fmt.Errorf("AI tool run_sql only allows read-only queries (got %s)", first.text)
		}
	}
	if nonEmpty == 0 {
		return fmt.Errorf("SQL query is required")
	}
	return nil
}

// AIDescribeSources returns schema metadata for registered sources and workspace tables.
// No row data is read or returned.
func (e *Engine) AIDescribeSources(ctx context.Context, sc SessionContext) ([]AISourceDescription, error) {
	out := make([]AISourceDescription, 0, len(sc.Sources))
	for _, src := range sc.Sources {
		desc := AISourceDescription{
			Name:   src.Name,
			Kind:   "source",
			Format: src.Format,
		}
		if IsValidIdentifier(src.Name) && !IsAttachedDBFormat(src.Format) {
			if cols, err := e.describeSourceColumns(ctx, sc, src.Name); err == nil {
				desc.Columns = cols
			}
		}
		out = append(out, desc)
	}

	if sc.WorkspaceID > 0 {
		if tables, err := e.ListWorkspaceTables(ctx, sc.WorkspaceID); err == nil {
			for _, tbl := range tables {
				name := tbl.Name
				if tbl.Schema != "" && tbl.Schema != "main" {
					name = tbl.Schema + "." + tbl.Name
				}
				cols := make([]ColumnInfo, 0, len(tbl.Columns))
				for _, c := range tbl.Columns {
					cols = append(cols, ColumnInfo{Name: c.Name, Type: c.Type})
				}
				out = append(out, AISourceDescription{
					Name:    name,
					Kind:    "workspace_table",
					Format:  tbl.Type,
					Columns: cols,
				})
			}
		}
	}

	return out, nil
}

func (e *Engine) describeSourceColumns(ctx context.Context, sc SessionContext, name string) ([]ColumnInfo, error) {
	res, err := e.ExecuteSQLWithOptions(ctx, fmt.Sprintf("DESCRIBE %s", quoteIdent(name)), sc, ExecuteSQLOptions{
		MaxRows: 200,
	})
	if err != nil {
		return nil, err
	}
	cols := make([]ColumnInfo, 0, len(res.Rows))
	for _, row := range res.Rows {
		if len(row) < 2 {
			continue
		}
		colName := fmt.Sprint(row[0])
		colType := fmt.Sprint(row[1])
		cols = append(cols, ColumnInfo{Name: colName, Type: colType})
	}
	return cols, nil
}

// AISummarizeSource returns summary statistics for a registered source or workspace table.
func (e *Engine) AISummarizeSource(ctx context.Context, sc SessionContext, targetType, name, schemaName string, samplePercent int) (*SummaryResult, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, fmt.Errorf("source or table name is required")
	}
	if samplePercent <= 0 || samplePercent > 100 {
		samplePercent = 100
	}
	if strings.EqualFold(strings.TrimSpace(targetType), "workspace_table") {
		if sc.WorkspaceID <= 0 {
			return nil, fmt.Errorf("workspace_id is required to summarize a workspace table")
		}
		if schemaName == "" {
			schemaName = "main"
		}
		return e.SummarizeWorkspaceTable(ctx, sc.WorkspaceID, schemaName, trimmedName, samplePercent)
	}
	return e.SummarizeSource(ctx, trimmedName, sc, samplePercent)
}

// AIRunSQL executes a validated read-only SQL query with bounded row output.
func (e *Engine) AIRunSQL(ctx context.Context, sc SessionContext, rawSQL string, maxRows int) (*QueryResult, error) {
	if err := ValidateReadOnlySQL(rawSQL); err != nil {
		return nil, err
	}
	if maxRows <= 0 {
		maxRows = defaultAIToolMaxRows
	}
	if maxRows > maxAIToolRows {
		maxRows = maxAIToolRows
	}
	return e.ExecuteSQLWithOptions(ctx, rawSQL, sc, ExecuteSQLOptions{
		MaxRows: maxRows,
	})
}

func normalizeAIChartType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "bar", "stacked_bar", "line", "multi_line", "area", "scatter", "kpi":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "bar"
	}
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return x, true
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		if v == nil {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	}
}

func findColIndex(cols []ColumnInfo, name string) int {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return -1
	}
	for i, c := range cols {
		if strings.ToLower(c.Name) == target {
			return i
		}
	}
	return -1
}

// BuildAIChartSpec converts a QueryResult into a ChartRenderer-compatible AIChartSpec.
func BuildAIChartSpec(title, chartType, xCol, yCol, rawSQL string, res *QueryResult) (*AIChartSpec, error) {
	if res == nil || len(res.Columns) == 0 {
		return nil, fmt.Errorf("query result is empty")
	}
	ct := normalizeAIChartType(chartType)
	if strings.TrimSpace(title) == "" {
		title = "AI Chart"
	}

	var dataJSON []byte
	var err error

	switch ct {
	case "kpi":
		yIdx := findColIndex(res.Columns, yCol)
		if yIdx < 0 {
			yIdx = 0
		}
		if len(res.Rows) == 0 || yIdx >= len(res.Rows[0]) {
			return nil, fmt.Errorf("kpi chart requires at least one row")
		}
		val, ok := toFloat64(res.Rows[0][yIdx])
		if !ok {
			return nil, fmt.Errorf("column %q is not numeric", res.Columns[yIdx].Name)
		}
		yCol = res.Columns[yIdx].Name
		payload := map[string]any{
			"mode":  "kpi",
			"value": val,
			"label": title,
		}
		dataJSON, err = json.Marshal(payload)
	case "scatter":
		xIdx := findColIndex(res.Columns, xCol)
		yIdx := findColIndex(res.Columns, yCol)
		if xIdx < 0 {
			xIdx = 0
		}
		if yIdx < 0 {
			if len(res.Columns) > 1 {
				yIdx = 1
			} else {
				yIdx = 0
			}
		}
		xCol = res.Columns[xIdx].Name
		yCol = res.Columns[yIdx].Name
		points := make([]map[string]any, 0, len(res.Rows))
		for _, row := range res.Rows {
			if xIdx >= len(row) || yIdx >= len(row) {
				continue
			}
			xv, xok := toFloat64(row[xIdx])
			yv, yok := toFloat64(row[yIdx])
			if !xok || !yok {
				continue
			}
			points = append(points, map[string]any{"x": xv, "y": yv})
		}
		payload := map[string]any{
			"mode":   "scatter",
			"points": points,
		}
		dataJSON, err = json.Marshal(payload)
	default:
		xIdx := findColIndex(res.Columns, xCol)
		yIdx := findColIndex(res.Columns, yCol)
		if xIdx < 0 {
			xIdx = 0
		}
		if yIdx < 0 {
			if len(res.Columns) > 1 {
				yIdx = 1
			} else {
				yIdx = 0
			}
		}
		xCol = res.Columns[xIdx].Name
		yCol = res.Columns[yIdx].Name
		type simplePoint struct {
			Label string  `json:"label"`
			Value float64 `json:"value"`
		}
		points := make([]simplePoint, 0, len(res.Rows))
		for _, row := range res.Rows {
			if xIdx >= len(row) || yIdx >= len(row) {
				continue
			}
			yv, ok := toFloat64(row[yIdx])
			if !ok {
				continue
			}
			points = append(points, simplePoint{
				Label: fmt.Sprint(row[xIdx]),
				Value: yv,
			})
		}
		if ct == "stacked_bar" || ct == "multi_line" {
			ct = "bar"
			if strings.EqualFold(chartType, "multi_line") {
				ct = "line"
			}
		}
		dataJSON, err = json.Marshal(points)
	}
	if err != nil {
		return nil, fmt.Errorf("marshal chart data: %w", err)
	}

	return &AIChartSpec{
		Title:     strings.TrimSpace(title),
		ChartType: ct,
		XColumn:   xCol,
		YColumn:   yCol,
		DataJSON:  string(dataJSON),
		SQL:       strings.TrimSpace(rawSQL),
	}, nil
}

// ExecuteAITool dispatches a named AI analyst tool call safely against Engine.
// When allowRowData is false, run_sql returns only column metadata and row count
// rather than raw row values to the LLM caller.
func ExecuteAITool(ctx context.Context, e *Engine, sc SessionContext, name, argsJSON string, allowRowData bool) (string, *AIChartSpec, error) {
	if e == nil {
		return "", nil, fmt.Errorf("duckdb engine is unavailable")
	}
	trimmedArgs := strings.TrimSpace(argsJSON)
	if trimmedArgs == "" {
		trimmedArgs = "{}"
	}

	switch strings.TrimSpace(name) {
	case "describe_sources":
		sources, err := e.AIDescribeSources(ctx, sc)
		if err != nil {
			return "", nil, err
		}
		b, err := json.Marshal(map[string]any{"sources": sources})
		return string(b), nil, err

	case "summarize_source":
		var args struct {
			TargetType    string `json:"target_type"`
			Name          string `json:"name"`
			Schema        string `json:"schema"`
			SamplePercent int    `json:"sample_percent"`
		}
		if err := json.Unmarshal([]byte(trimmedArgs), &args); err != nil {
			return "", nil, fmt.Errorf("invalid summarize_source arguments: %w", err)
		}
		summary, err := e.AISummarizeSource(ctx, sc, args.TargetType, args.Name, args.Schema, args.SamplePercent)
		if err != nil {
			return "", nil, err
		}
		if !allowRowData {
			// Strip sample enum values when row-data egress is disabled.
			for i := range summary.Columns {
				summary.Columns[i].TopValues = nil
				summary.Columns[i].Min = ""
				summary.Columns[i].Max = ""
			}
		}
		b, err := json.Marshal(summary)
		return string(b), nil, err

	case "run_sql":
		var args struct {
			SQL     string `json:"sql"`
			MaxRows int    `json:"max_rows"`
		}
		if err := json.Unmarshal([]byte(trimmedArgs), &args); err != nil {
			return "", nil, fmt.Errorf("invalid run_sql arguments: %w", err)
		}
		res, err := e.AIRunSQL(ctx, sc, args.SQL, args.MaxRows)
		if err != nil {
			return "", nil, err
		}
		payload := map[string]any{
			"columns":     res.Columns,
			"row_count":   res.RowCount,
			"truncated":   res.Truncated,
			"duration_ms": res.DurationMs,
		}
		if allowRowData {
			payload["rows"] = res.Rows
		} else {
			payload["note"] = "row data withheld because allow_row_data is disabled"
		}
		b, err := json.Marshal(payload)
		return string(b), nil, err

	case "create_chart":
		var args struct {
			Title     string `json:"title"`
			ChartType string `json:"chart_type"`
			XColumn   string `json:"x_column"`
			YColumn   string `json:"y_column"`
			SQL       string `json:"sql"`
		}
		if err := json.Unmarshal([]byte(trimmedArgs), &args); err != nil {
			return "", nil, fmt.Errorf("invalid create_chart arguments: %w", err)
		}
		res, err := e.AIRunSQL(ctx, sc, args.SQL, maxAIToolRows)
		if err != nil {
			return "", nil, err
		}
		spec, err := BuildAIChartSpec(args.Title, args.ChartType, args.XColumn, args.YColumn, args.SQL, res)
		if err != nil {
			return "", nil, err
		}
		b, err := json.Marshal(map[string]any{
			"title":      spec.Title,
			"chart_type": spec.ChartType,
			"x_column":   spec.XColumn,
			"y_column":   spec.YColumn,
			"row_count":  res.RowCount,
		})
		return string(b), spec, err

	default:
		return "", nil, fmt.Errorf("unknown AI tool %q", name)
	}
}
