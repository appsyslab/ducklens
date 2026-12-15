package dashboards

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type CrossFilter struct {
	Column string `json:"column"`
	Value  string `json:"value"`
}

type RefreshDashboardRequest struct {
	Params       []duckengine.QueryParam `json:"params"`
	CrossFilters []CrossFilter           `json:"cross_filters"`
}

type LayoutItem struct {
	ID      int64 `json:"id"`
	Order   int   `json:"order"`
	ColSpan int   `json:"col_span"`
}

type UpdateLayoutRequest struct {
	Items []LayoutItem `json:"items"`
}

type vizLayout struct {
	Order   int `json:"order"`
	ColSpan int `json:"col_span"`
}

type vizConfig struct {
	SeriesColumn     string   `json:"series_column,omitempty"`
	YColumns         []string `json:"y_columns,omitempty"`
	SizeColumn       string   `json:"size_column,omitempty"`
	ColorColumn      string   `json:"color_column,omitempty"`
	LabelColumn      string   `json:"label_column,omitempty"`
	ComparisonColumn string   `json:"comparison_column,omitempty"`
	Prefix           string   `json:"prefix,omitempty"`
	Suffix           string   `json:"suffix,omitempty"`
	Decimals         *int     `json:"decimals,omitempty"`
}

type chartPoint struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type multiSeriesPoint struct {
	Label  string             `json:"label"`
	Values map[string]float64 `json:"values"`
}

type multiSeriesPayload struct {
	Mode   string             `json:"mode"`
	Series []string           `json:"series"`
	Points []multiSeriesPoint `json:"points"`
}

type scatterPoint struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Label  string  `json:"label,omitempty"`
	Series string  `json:"series,omitempty"`
	Size   float64 `json:"size,omitempty"`
}

type scatterPayload struct {
	Mode   string         `json:"mode"`
	Points []scatterPoint `json:"points"`
}

type kpiPayload struct {
	Mode       string    `json:"mode"`
	Value      float64   `json:"value"`
	Label      string    `json:"label,omitempty"`
	Comparison *float64  `json:"comparison,omitempty"`
	Delta      *float64  `json:"delta,omitempty"`
	DeltaPct   *float64  `json:"delta_pct,omitempty"`
	Prefix     string    `json:"prefix,omitempty"`
	Suffix     string    `json:"suffix,omitempty"`
	Decimals   *int      `json:"decimals,omitempty"`
	Sparkline  []float64 `json:"sparkline,omitempty"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	vizList, err := model.Query[models.Visualization]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", ws.ID).
		Latest("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	sc.WorkspaceID = ws.ID

	var req RefreshDashboardRequest
	if bound, bindErr := r.Bind[RefreshDashboardRequest](); bindErr == nil {
		req = bound
	}

	activeFilters := make([]CrossFilter, 0, len(req.CrossFilters))
	for _, cf := range req.CrossFilters {
		col := strings.TrimSpace(cf.Column)
		if col != "" {
			activeFilters = append(activeFilters, CrossFilter{Column: col, Value: cf.Value})
		}
	}
	isEphemeral := len(activeFilters) > 0

	updated := make([]models.Visualization, 0, len(vizList))
	errorsMap := make(map[int64]string)

	for _, viz := range vizList {
		if strings.TrimSpace(viz.SQL) == "" {
			updated = append(updated, viz)
			continue
		}

		mergedParams := mergeVisualizationParams(viz.ParamsJSON, req.Params)
		resolvedSQL, paramErr := duckengine.SubstituteSQLParams(viz.SQL, mergedParams)
		if paramErr != nil {
			errorsMap[viz.ID] = paramErr.Error()
			updated = append(updated, viz)
			continue
		}

		maxRows := 250
		if viz.ChartType == "scatter" {
			maxRows = 500
		}

		res, execErr := services.From(r).DuckDB.ExecuteSQL(r, resolvedSQL, sc, maxRows)
		if execErr != nil {
			errorsMap[viz.ID] = execErr.Error()
			updated = append(updated, viz)
			continue
		}

		if isEphemeral {
			res = applyCrossFilters(res, activeFilters)
		}

		if encoded, ok := buildVisualizationDataJSON(viz, res); ok {
			viz.DataJSON = encoded
			if !isEphemeral {
				_ = model.Save(r, &viz)
			}
		}

		updated = append(updated, viz)
	}

	return web.JSON(map[string]any{
		"visualizations": updated,
		"errors":         errorsMap,
	})
}

func UpdateLayout(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	req, err := r.Bind[UpdateLayoutRequest]()
	if err != nil {
		return web.Fail(err)
	}

	vizList, err := model.Query[models.Visualization]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", ws.ID).
		Latest("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	layoutByID := make(map[int64]vizLayout, len(req.Items))
	for idx, item := range req.Items {
		colSpan := item.ColSpan
		if colSpan < 1 {
			colSpan = 1
		}
		if colSpan > 2 {
			colSpan = 2
		}
		order := item.Order
		if order < 0 {
			order = idx
		}
		layoutByID[item.ID] = vizLayout{Order: order, ColSpan: colSpan}
	}

	updated := make([]models.Visualization, 0, len(vizList))
	for _, viz := range vizList {
		if l, ok := layoutByID[viz.ID]; ok {
			if b, mErr := json.Marshal(l); mErr == nil {
				viz.LayoutJSON = string(b)
				if saveErr := model.Save(r, &viz); saveErr != nil {
					return web.Fail(saveErr)
				}
			}
		}
		updated = append(updated, viz)
	}

	return web.JSON(map[string]any{
		"visualizations": updated,
	})
}

func applyCrossFilters(res *duckengine.QueryResult, filters []CrossFilter) *duckengine.QueryResult {
	if res == nil || len(filters) == 0 || len(res.Columns) == 0 {
		return res
	}

	type colFilter struct {
		idx   int
		value string
	}
	matched := make([]colFilter, 0, len(filters))
	for _, f := range filters {
		for i, c := range res.Columns {
			if strings.EqualFold(c.Name, f.Column) {
				matched = append(matched, colFilter{idx: i, value: f.Value})
				break
			}
		}
	}
	if len(matched) == 0 {
		return res
	}

	filteredRows := make([][]any, 0, len(res.Rows))
	for _, row := range res.Rows {
		keep := true
		for _, mf := range matched {
			if mf.idx >= len(row) {
				keep = false
				break
			}
			cellStr := ""
			if row[mf.idx] != nil {
				cellStr = fmt.Sprintf("%v", row[mf.idx])
			}
			if cellStr != mf.value {
				keep = false
				break
			}
		}
		if keep {
			filteredRows = append(filteredRows, row)
		}
	}

	return &duckengine.QueryResult{
		Columns:    res.Columns,
		Rows:       filteredRows,
		RowCount:   len(filteredRows),
		Truncated:  res.Truncated,
		DurationMs: res.DurationMs,
		Profile:    res.Profile,
	}
}

func parseVizConfig(raw string) vizConfig {
	if strings.TrimSpace(raw) == "" {
		return vizConfig{}
	}
	var cfg vizConfig
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg
}

func findColumnIndex(cols []duckengine.ColumnInfo, name string) int {
	target := strings.TrimSpace(name)
	if target == "" {
		return -1
	}
	for i, c := range cols {
		if c.Name == target {
			return i
		}
	}
	return -1
}

func buildVisualizationDataJSON(viz models.Visualization, res *duckengine.QueryResult) (string, bool) {
	if res == nil {
		return "", false
	}
	cfg := parseVizConfig(viz.ConfigJSON)

	switch viz.ChartType {
	case "stacked_bar", "multi_line":
		return buildMultiSeriesJSON(viz, cfg, res)
	case "scatter":
		return buildScatterJSON(viz, cfg, res)
	case "kpi":
		return buildKPIJSON(viz, cfg, res)
	default:
		// Legacy bar / line / area
		xIdx := findColumnIndex(res.Columns, viz.XColumn)
		yIdx := findColumnIndex(res.Columns, viz.YColumn)
		if xIdx < 0 || yIdx < 0 {
			return "", false
		}
		pts := make([]chartPoint, 0, min(len(res.Rows), 40))
		for i, row := range res.Rows {
			if i >= 40 {
				break
			}
			lbl := fmt.Sprintf("%v", row[xIdx])
			if row[xIdx] == nil {
				lbl = fmt.Sprintf("Row %d", i+1)
			}
			pts = append(pts, chartPoint{Label: lbl, Value: toFloat64(row[yIdx])})
		}
		b, err := json.Marshal(pts)
		return string(b), err == nil
	}
}

func buildMultiSeriesJSON(viz models.Visualization, cfg vizConfig, res *duckengine.QueryResult) (string, bool) {
	xIdx := findColumnIndex(res.Columns, viz.XColumn)
	if xIdx < 0 {
		return "", false
	}

	// Long/tidy format when series_column is specified.
	if seriesIdx := findColumnIndex(res.Columns, cfg.SeriesColumn); seriesIdx >= 0 {
		yIdx := findColumnIndex(res.Columns, viz.YColumn)
		if yIdx < 0 {
			return "", false
		}
		seriesOrder := make([]string, 0)
		seriesSeen := make(map[string]bool)
		labelOrder := make([]string, 0)
		byLabel := make(map[string]map[string]float64)

		for i, row := range res.Rows {
			lbl := fmt.Sprintf("%v", row[xIdx])
			if row[xIdx] == nil {
				lbl = fmt.Sprintf("Row %d", i+1)
			}
			ser := fmt.Sprintf("%v", row[seriesIdx])
			if row[seriesIdx] == nil || strings.TrimSpace(ser) == "" {
				ser = "(null)"
			}
			if !seriesSeen[ser] {
				if len(seriesOrder) >= 12 {
					continue
				}
				seriesSeen[ser] = true
				seriesOrder = append(seriesOrder, ser)
			}
			if _, ok := byLabel[lbl]; !ok {
				if len(labelOrder) >= 40 {
					continue
				}
				labelOrder = append(labelOrder, lbl)
				byLabel[lbl] = make(map[string]float64)
			}
			byLabel[lbl][ser] += toFloat64(row[yIdx])
		}

		sort.Strings(seriesOrder)
		pts := make([]multiSeriesPoint, 0, len(labelOrder))
		for _, lbl := range labelOrder {
			pts = append(pts, multiSeriesPoint{Label: lbl, Values: byLabel[lbl]})
		}
		payload := multiSeriesPayload{Mode: "multi_series", Series: seriesOrder, Points: pts}
		b, err := json.Marshal(payload)
		return string(b), err == nil
	}

	// Wide format: multiple y_columns (or fallback to [viz.YColumn]).
	yCols := cfg.YColumns
	if len(yCols) == 0 && strings.TrimSpace(viz.YColumn) != "" {
		yCols = []string{viz.YColumn}
	}
	yIndices := make([]int, 0, len(yCols))
	seriesNames := make([]string, 0, len(yCols))
	for _, yc := range yCols {
		if idx := findColumnIndex(res.Columns, yc); idx >= 0 {
			yIndices = append(yIndices, idx)
			seriesNames = append(seriesNames, res.Columns[idx].Name)
		}
	}
	if len(yIndices) == 0 {
		return "", false
	}

	pts := make([]multiSeriesPoint, 0, min(len(res.Rows), 40))
	for i, row := range res.Rows {
		if i >= 40 {
			break
		}
		lbl := fmt.Sprintf("%v", row[xIdx])
		if row[xIdx] == nil {
			lbl = fmt.Sprintf("Row %d", i+1)
		}
		vals := make(map[string]float64, len(yIndices))
		for j, idx := range yIndices {
			vals[seriesNames[j]] = toFloat64(row[idx])
		}
		pts = append(pts, multiSeriesPoint{Label: lbl, Values: vals})
	}
	payload := multiSeriesPayload{Mode: "multi_series", Series: seriesNames, Points: pts}
	b, err := json.Marshal(payload)
	return string(b), err == nil
}

func buildScatterJSON(viz models.Visualization, cfg vizConfig, res *duckengine.QueryResult) (string, bool) {
	xIdx := findColumnIndex(res.Columns, viz.XColumn)
	yIdx := findColumnIndex(res.Columns, viz.YColumn)
	if xIdx < 0 || yIdx < 0 {
		return "", false
	}
	labelIdx := findColumnIndex(res.Columns, cfg.LabelColumn)
	seriesIdx := findColumnIndex(res.Columns, cfg.ColorColumn)
	if seriesIdx < 0 {
		seriesIdx = findColumnIndex(res.Columns, cfg.SeriesColumn)
	}
	sizeIdx := findColumnIndex(res.Columns, cfg.SizeColumn)

	pts := make([]scatterPoint, 0, min(len(res.Rows), 400))
	for i, row := range res.Rows {
		if i >= 400 {
			break
		}
		pt := scatterPoint{
			X: toFloat64(row[xIdx]),
			Y: toFloat64(row[yIdx]),
		}
		if labelIdx >= 0 && row[labelIdx] != nil {
			pt.Label = fmt.Sprintf("%v", row[labelIdx])
		}
		if seriesIdx >= 0 && row[seriesIdx] != nil {
			pt.Series = fmt.Sprintf("%v", row[seriesIdx])
		}
		if sizeIdx >= 0 && row[sizeIdx] != nil {
			pt.Size = toFloat64(row[sizeIdx])
		}
		pts = append(pts, pt)
	}
	payload := scatterPayload{Mode: "scatter", Points: pts}
	b, err := json.Marshal(payload)
	return string(b), err == nil
}

func buildKPIJSON(viz models.Visualization, cfg vizConfig, res *duckengine.QueryResult) (string, bool) {
	yIdx := findColumnIndex(res.Columns, viz.YColumn)
	if yIdx < 0 {
		return "", false
	}
	xIdx := findColumnIndex(res.Columns, viz.XColumn)
	compIdx := findColumnIndex(res.Columns, cfg.ComparisonColumn)

	payload := kpiPayload{
		Mode:     "kpi",
		Label:    viz.Name,
		Prefix:   cfg.Prefix,
		Suffix:   cfg.Suffix,
		Decimals: cfg.Decimals,
	}

	if len(res.Rows) == 0 {
		b, err := json.Marshal(payload)
		return string(b), err == nil
	}

	// If multiple rows are returned, use the last row as the headline value and
	// capture up to 30 rows as an optional sparkline.
	headlineRow := res.Rows[len(res.Rows)-1]
	payload.Value = toFloat64(headlineRow[yIdx])
	if xIdx >= 0 && headlineRow[xIdx] != nil {
		payload.Label = fmt.Sprintf("%v", headlineRow[xIdx])
	}
	if compIdx >= 0 && headlineRow[compIdx] != nil {
		comp := toFloat64(headlineRow[compIdx])
		delta := payload.Value - comp
		payload.Comparison = &comp
		payload.Delta = &delta
		if comp != 0 {
			pct := math.Round((delta/math.Abs(comp))*1000) / 10
			payload.DeltaPct = &pct
		}
	}
	if len(res.Rows) > 1 {
		start := 0
		if len(res.Rows) > 30 {
			start = len(res.Rows) - 30
		}
		spark := make([]float64, 0, len(res.Rows)-start)
		for _, row := range res.Rows[start:] {
			spark = append(spark, toFloat64(row[yIdx]))
		}
		payload.Sparkline = spark
	}

	b, err := json.Marshal(payload)
	return string(b), err == nil
}

func mergeVisualizationParams(savedJSON string, overrides []duckengine.QueryParam) []duckengine.QueryParam {
	byName := make(map[string]duckengine.QueryParam)
	order := make([]string, 0)

	if strings.TrimSpace(savedJSON) != "" {
		var saved []duckengine.QueryParam
		if err := json.Unmarshal([]byte(savedJSON), &saved); err == nil {
			for _, p := range saved {
				name := strings.TrimSpace(p.Name)
				if name == "" {
					continue
				}
				if _, exists := byName[name]; !exists {
					order = append(order, name)
				}
				byName[name] = p
			}
		}
	}

	for _, p := range overrides {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		if existing, exists := byName[name]; exists {
			if strings.TrimSpace(p.Type) != "" {
				existing.Type = p.Type
			}
			if p.Value != "" {
				existing.Value = p.Value
			}
			if p.Default != "" {
				existing.Default = p.Default
			}
			byName[name] = existing
		} else {
			order = append(order, name)
			byName[name] = p
		}
	}

	out := make([]duckengine.QueryParam, 0, len(order))
	for _, name := range order {
		out = append(out, byName[name])
	}
	return out
}

func toFloat64(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case int32:
		return float64(n)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f
	default:
		f, _ := strconv.ParseFloat(fmt.Sprintf("%v", v), 64)
		return f
	}
}
