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
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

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

	updated := make([]models.Visualization, 0, len(vizList))
	errorsMap := make(map[int64]string)

	for _, viz := range vizList {
		if strings.TrimSpace(viz.SQL) == "" {
			updated = append(updated, viz)
			continue
		}

		res, execErr := services.From(r).DuckDB.ExecuteSQL(r, viz.SQL, sc, 100)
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
