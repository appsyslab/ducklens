package visualizations

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
)

type CreateVisualization struct {
	Name       string `json:"name"`
	ChartType  string `json:"chart_type"`
	SQL        string `json:"sql"`
	ParamsJSON string `json:"params_json"`
	XColumn    string `json:"x_column"`
	YColumn    string `json:"y_column"`
	DataJSON   string `json:"data_json"`
}

func (f *CreateVisualization) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.ChartType, rule.Required, rule.In("bar", "line", "area")),
		rule.Field(&f.XColumn, rule.Required, rule.Max(128)),
		rule.Field(&f.YColumn, rule.Required, rule.Max(128)),
	)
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

	form, err := r.Validate[CreateVisualization]()
	if err != nil {
		return web.Fail(err)
	}

	dataJSON := form.DataJSON
	if strings.TrimSpace(dataJSON) == "" {
		dataJSON = "[]"
	}
	paramsJSON := strings.TrimSpace(form.ParamsJSON)
	if paramsJSON == "" {
		paramsJSON = "[]"
	}

	viz := models.Visualization{
		UserID:      user.ID,
		WorkspaceID: ws.ID,
		Name:        strings.TrimSpace(form.Name),
		ChartType:   form.ChartType,
		SQL:         strings.TrimSpace(form.SQL),
		ParamsJSON:  paramsJSON,
		XColumn:     strings.TrimSpace(form.XColumn),
		YColumn:     strings.TrimSpace(form.YColumn),
		DataJSON:    dataJSON,
	}
	if err := model.Create(r, &viz); err != nil {
		return web.Fail(err)
	}

	return web.Created(viz)
}

func Destroy(r *web.Request) *web.Response {
	viz, err := model.FromRoute[models.Visualization](r, "visualization")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteVisualization(&viz)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &viz); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
