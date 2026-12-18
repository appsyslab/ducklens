package datadiffs

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type RunDataDiffRequest struct {
	Left           duckengine.DiffTarget `json:"left"`
	Right          duckengine.DiffTarget `json:"right"`
	KeyColumns     []string              `json:"key_columns"`
	SamplePct      int                   `json:"sample_pct"`
	MaxChangedRows int                   `json:"max_changed_rows"`
}

func (f *RunDataDiffRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.KeyColumns, rule.Required),
	)
}

type CreateDataDiff struct {
	Name            string `json:"name"`
	LeftTargetJSON  string `json:"left_target_json"`
	RightTargetJSON string `json:"right_target_json"`
	KeyColumnsJSON  string `json:"key_columns_json"`
	SamplePct       int    `json:"sample_pct"`
}

func (f *CreateDataDiff) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.LeftTargetJSON, rule.Required),
		rule.Field(&f.RightTargetJSON, rule.Required),
		rule.Field(&f.KeyColumnsJSON, rule.Required),
	)
}

func Run(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[RunDataDiffRequest]()
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	sc.WorkspaceID = ws.ID

	res, diffErr := services.From(r).DuckDB.RunDataDiff(r, sc, duckengine.DiffRequest{
		Left:           form.Left,
		Right:          form.Right,
		KeyColumns:     form.KeyColumns,
		SamplePct:      form.SamplePct,
		MaxChangedRows: form.MaxChangedRows,
	})
	if diffErr != nil {
		return web.JSON(map[string]any{
			"error": diffErr.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{
		"result": res,
	})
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

	form, err := r.Validate[CreateDataDiff]()
	if err != nil {
		return web.Fail(err)
	}

	samplePct := form.SamplePct
	if samplePct != 1 && samplePct != 10 && samplePct != 25 {
		samplePct = 100
	}

	diff := models.DataDiff{
		UserID:          user.ID,
		WorkspaceID:     ws.ID,
		Name:            strings.TrimSpace(form.Name),
		LeftTargetJSON:  strings.TrimSpace(form.LeftTargetJSON),
		RightTargetJSON: strings.TrimSpace(form.RightTargetJSON),
		KeyColumnsJSON:  strings.TrimSpace(form.KeyColumnsJSON),
		SamplePct:       samplePct,
	}
	if err := model.Create(r, &diff); err != nil {
		return web.Fail(err)
	}

	return web.Created(diff)
}

func Destroy(r *web.Request) *web.Response {
	diff, err := model.FromRoute[models.DataDiff](r, "diff")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteDataDiff(&diff)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &diff); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
