package s3profiles

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type CreateProfile struct {
	Name            string `json:"name"`
	AuthType        string `json:"auth_type"`
	Region          string `json:"region"`
	Endpoint        string `json:"endpoint"`
	URLStyle        string `json:"url_style"`
	AWSProfile      string `json:"aws_profile"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token"`
}

func (f *CreateProfile) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.AuthType, rule.Required, rule.In("credential_chain", "keys", "anonymous")),
		rule.Field(&f.Region, rule.Max(64)),
		rule.Field(&f.Endpoint, rule.Max(255)),
		rule.Field(&f.URLStyle, rule.In("", "vhost", "path")),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[CreateProfile]()
	if err != nil {
		return web.Fail(err)
	}

	if endpoint := strings.TrimSpace(form.Endpoint); endpoint != "" {
		allowPrivate := !services.From(r).Security.IsSharedMode()
		if err := services.ValidateExternalURL(endpoint, true, allowPrivate); err != nil {
			return web.Invalid("endpoint", err.Error())
		}
	}

	name := strings.TrimSpace(form.Name)
	exists, err := model.Query[models.S3Profile]().
		Where("user_id", "=", user.ID).
		Where("name", "=", name).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "An S3 profile with this name already exists.")
	}

	if form.AuthType == "keys" && (strings.TrimSpace(form.AccessKeyID) == "" || strings.TrimSpace(form.SecretAccessKey) == "") {
		return web.Invalid("access_key_id", "Access Key ID and Secret Access Key are required for key authentication.")
	}

	encryptedSecret := ""
	if form.SecretAccessKey != "" {
		enc, err := crypt.EncryptString(r, form.SecretAccessKey)
		if err != nil {
			return web.Fail(err)
		}
		encryptedSecret = enc
	}

	encryptedToken := ""
	if form.SessionToken != "" {
		enc, err := crypt.EncryptString(r, form.SessionToken)
		if err != nil {
			return web.Fail(err)
		}
		encryptedToken = enc
	}

	region := strings.TrimSpace(form.Region)
	if region == "" {
		region = "us-east-1"
	}

	urlStyle := form.URLStyle
	if urlStyle == "" {
		urlStyle = "vhost"
	}

	profile := models.S3Profile{
		UserID:          user.ID,
		Name:            name,
		AuthType:        form.AuthType,
		Region:          region,
		Endpoint:        strings.TrimSpace(form.Endpoint),
		URLStyle:        urlStyle,
		AWSProfile:      strings.TrimSpace(form.AWSProfile),
		AccessKeyID:     strings.TrimSpace(form.AccessKeyID),
		SecretAccessKey: encryptedSecret,
		SessionToken:    encryptedToken,
	}
	if err := model.Create(r, &profile); err != nil {
		return web.Fail(err)
	}

	return web.Created(profile)
}

func Destroy(r *web.Request) *web.Response {
	profile, err := model.FromRoute[models.S3Profile](r, "profile")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteS3Profile(&profile)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &profile); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
