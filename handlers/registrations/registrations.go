package registrations

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type SignUp struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

func registrationDisabledResponse() *web.Response {
	return web.JSON(map[string]any{
		"error": "Account registration is disabled by server policy (DUCKLENS_ALLOW_REGISTRATION=false).",
	}).WithStatus(http.StatusForbidden)
}

func Create(r *web.Request) *web.Response {
	if !services.From(r).Security.RegistrationEnabled {
		return registrationDisabledResponse()
	}
	return inertia.Render("Auth/Register")
}

func Store(r *web.Request) *web.Response {
	if !services.From(r).Security.RegistrationEnabled {
		return registrationDisabledResponse()
	}
	form, err := r.Validate[SignUp]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user := models.User{
		Name:     form.Name,
		Email:    form.Email,
		Password: hashed,
	}
	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard")
}
