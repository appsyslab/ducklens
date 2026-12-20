package ucconnections

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type CreateUCConnection struct {
	Name          string `json:"name"`
	Endpoint      string `json:"endpoint"`
	CatalogName   string `json:"catalog_name"`
	DefaultSchema string `json:"default_schema"`
	AWSRegion     string `json:"aws_region"`
	Token         string `json:"token"`
}

func (f *CreateUCConnection) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Endpoint, rule.Required, rule.Max(512)),
		rule.Field(&f.CatalogName, rule.Required, rule.Max(128)),
		rule.Field(&f.Token, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[CreateUCConnection]()
	if err != nil {
		return web.Fail(err)
	}

	isShared := services.From(r).Security.IsSharedMode()
	if err := services.ValidateExternalURL(form.Endpoint, !isShared, !isShared); err != nil {
		return web.Invalid("endpoint", err.Error())
	}

	name := strings.TrimSpace(form.Name)
	if !duckengine.IsValidIdentifier(name) {
		return web.Invalid("name", "Alias must start with a letter or underscore and contain only letters, numbers, and underscores.")
	}

	exists, err := model.Query[models.UCConnection]().
		Where("user_id", "=", user.ID).
		Where("name", "=", name).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A Unity Catalog connection with this alias already exists.")
	}

	encryptedToken, err := crypt.EncryptString(r, strings.TrimSpace(form.Token))
	if err != nil {
		return web.Fail(err)
	}

	defaultSchema := strings.TrimSpace(form.DefaultSchema)
	if defaultSchema == "" {
		defaultSchema = "default"
	}

	conn := models.UCConnection{
		UserID:        user.ID,
		Name:          name,
		Endpoint:      strings.TrimRight(strings.TrimSpace(form.Endpoint), "/"),
		CatalogName:   strings.TrimSpace(form.CatalogName),
		DefaultSchema: defaultSchema,
		AWSRegion:     strings.TrimSpace(form.AWSRegion),
		Token:         encryptedToken,
	}
	if err := model.Create(r, &conn); err != nil {
		return web.Fail(err)
	}

	return web.Created(conn)
}

func Destroy(r *web.Request) *web.Response {
	conn, err := model.FromRoute[models.UCConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteUCConnection(&conn)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &conn); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
