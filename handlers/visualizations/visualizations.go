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

var allowedChartTypes = []string{
	"bar",
	"stacked_bar",
	"line",
	"multi_line",
	"area",
	"scatter",
	"kpi",
}

func isValidChartType(t string) bool {
	for _, allowed := range allowedChartTypes {
		if t == allowed {
			return true
		}
	}
	return false
}

type CreateVisualization struct {
	Name       string `json:"name"`
	ChartType  string `json:"chart_type"`
	SQL        string `json:"sql"`
	ParamsJSON string `json:"params_json"`
	XColumn    string `json:"x_column"`
	YColumn    string `json:"y_column"`
	DataJSON   string `json:"data_json"`
	ConfigJSON string `json:"config_json"`
	LayoutJSON string `json:"layout_json"`
}

func (f *CreateVisualization) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.ChartType, rule.Required, rule.In(allowedChartTypes...)),
		rule.Field(&f.XColumn, rule.Max(128)),
		rule.Field(&f.YColumn, rule.Required, rule.Max(128)),
	)
}

type UpdateVisualization struct {
	Name       *string `json:"name"`
	ChartType  *string `json:"chart_type"`
	SQL        *string `json:"sql"`
	ParamsJSON *string `json:"params_json"`
	XColumn    *string `json:"x_column"`
	YColumn    *string `json:"y_column"`
	DataJSON   *string `json:"data_json"`
	ConfigJSON *string `json:"config_json"`
	LayoutJSON *string `json:"layout_json"`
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

	xCol := strings.TrimSpace(form.XColumn)
	if form.ChartType != "kpi" && xCol == "" {
		return web.Invalid("x_column", "An X-axis column is required for this chart type.")
	}

	dataJSON := strings.TrimSpace(form.DataJSON)
	if dataJSON == "" {
		dataJSON = "[]"
	}
	paramsJSON := strings.TrimSpace(form.ParamsJSON)
	if paramsJSON == "" {
		paramsJSON = "[]"
	}
	configJSON := strings.TrimSpace(form.ConfigJSON)
	if configJSON == "" {
		configJSON = "{}"
	}
	layoutJSON := strings.TrimSpace(form.LayoutJSON)
	if layoutJSON == "" {
		layoutJSON = "{}"
	}

	viz := models.Visualization{
		UserID:      user.ID,
		WorkspaceID: ws.ID,
		Name:        strings.TrimSpace(form.Name),
		ChartType:   form.ChartType,
		SQL:         strings.TrimSpace(form.SQL),
		ParamsJSON:  paramsJSON,
		XColumn:     xCol,
		YColumn:     strings.TrimSpace(form.YColumn),
		DataJSON:    dataJSON,
		ConfigJSON:  configJSON,
		LayoutJSON:  layoutJSON,
	}
	if err := model.Create(r, &viz); err != nil {
		return web.Fail(err)
	}

	return web.Created(viz)
}

func Update(r *web.Request) *web.Response {
	viz, err := model.FromRoute[models.Visualization](r, "visualization")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateVisualization(&viz)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[UpdateVisualization]()
	if err != nil {
		return web.Fail(err)
	}

	if form.Name != nil {
		name := strings.TrimSpace(*form.Name)
		if name == "" || len(name) > 120 {
			return web.Invalid("name", "Name must be between 1 and 120 characters.")
		}
		viz.Name = name
	}
	if form.ChartType != nil {
		ct := strings.TrimSpace(*form.ChartType)
		if !isValidChartType(ct) {
			return web.Invalid("chart_type", "Unsupported chart type.")
		}
		viz.ChartType = ct
	}
	if form.SQL != nil {
		viz.SQL = strings.TrimSpace(*form.SQL)
	}
	if form.ParamsJSON != nil {
		pj := strings.TrimSpace(*form.ParamsJSON)
		if pj == "" {
			pj = "[]"
		}
		viz.ParamsJSON = pj
	}
	if form.XColumn != nil {
		xc := strings.TrimSpace(*form.XColumn)
		if len(xc) > 128 {
			return web.Invalid("x_column", "X column must be 128 characters or fewer.")
		}
		viz.XColumn = xc
	}
	if form.YColumn != nil {
		yc := strings.TrimSpace(*form.YColumn)
		if yc == "" || len(yc) > 128 {
			return web.Invalid("y_column", "Y column must be between 1 and 128 characters.")
		}
		viz.YColumn = yc
	}
	if form.DataJSON != nil {
		dj := strings.TrimSpace(*form.DataJSON)
		if dj == "" {
			dj = "[]"
		}
		viz.DataJSON = dj
	}
	if form.ConfigJSON != nil {
		cj := strings.TrimSpace(*form.ConfigJSON)
		if cj == "" {
			cj = "{}"
		}
		viz.ConfigJSON = cj
	}
	if form.LayoutJSON != nil {
		lj := strings.TrimSpace(*form.LayoutJSON)
		if lj == "" {
			lj = "{}"
		}
		viz.LayoutJSON = lj
	}

	if err := model.Save(r, &viz); err != nil {
		return web.Fail(err)
	}

	return web.JSON(viz)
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
