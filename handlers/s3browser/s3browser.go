package s3browser

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type BrowseRequest struct {
	Prefix string `json:"prefix"`
}

func (f *BrowseRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Prefix, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[BrowseRequest]()
	if err != nil {
		return web.Fail(err)
	}

	if err := services.ValidateObjectStorePrefix(form.Prefix); err != nil {
		return web.Invalid("prefix", err.Error())
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	files, err := services.From(r).DuckDB.BrowseS3(r, form.Prefix, sc)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{"files": files})
}
