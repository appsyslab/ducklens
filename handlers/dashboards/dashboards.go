package dashboards

import (
	"encoding/json"
	"fmt"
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

type RefreshDashboardRequest struct {
	Params []duckengine.QueryParam `json:"params"`
}

type chartPoint struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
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

		res, execErr := services.From(r).DuckDB.ExecuteSQL(r, resolvedSQL, sc, 100)
		if execErr != nil {
			errorsMap[viz.ID] = execErr.Error()
			updated = append(updated, viz)
			continue
		}

		xIdx, yIdx := -1, -1
		for i, c := range res.Columns {
			if c.Name == viz.XColumn {
				xIdx = i
			}
			if c.Name == viz.YColumn {
				yIdx = i
			}
		}
		if xIdx >= 0 && yIdx >= 0 {
			pts := make([]chartPoint, 0, min(len(res.Rows), 40))
			for i, row := range res.Rows {
				if i >= 40 {
					break
				}
				lbl := fmt.Sprintf("%v", row[xIdx])
				if row[xIdx] == nil {
					lbl = fmt.Sprintf("Row %d", i+1)
				}
				val := toFloat64(row[yIdx])
				pts = append(pts, chartPoint{Label: lbl, Value: val})
			}
			if b, err := json.Marshal(pts); err == nil {
				viz.DataJSON = string(b)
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
