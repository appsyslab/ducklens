package datasources

import (
	"encoding/json"
	"os"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type CreateSource struct {
	WorkspaceID      *int64 `json:"workspace_id"`
	Name             string `json:"name"`
	Path             string `json:"path"`
	SourceType       string `json:"source_type"`
	Format           string `json:"format"`
	S3ProfileID      *int64 `json:"s3_profile_id"`
	Delimiter        string `json:"delimiter"`
	Header           *bool  `json:"header"`
	IgnoreErrors     bool   `json:"ignore_errors"`
	HivePartitioning bool   `json:"hive_partitioning"`
	UnionByName      bool   `json:"union_by_name"`
}

func (f *CreateSource) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Path, rule.Required, rule.Max(2048)),
		rule.Field(&f.SourceType, rule.Required, rule.In("local", "s3")),
		rule.Field(&f.Format, rule.In("", "auto", "parquet", "csv", "delta", "iceberg")),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[CreateSource]()
	if err != nil {
		return web.Fail(err)
	}

	name := strings.TrimSpace(form.Name)
	if !duckengine.IsValidIdentifier(name) {
		return web.Invalid("name", "Name must start with a letter or underscore and contain only letters, numbers, and underscores.")
	}

	resolvedPath := strings.TrimSpace(form.Path)
	resolvedFormat := strings.ToLower(strings.TrimSpace(form.Format))
	if resolvedFormat == "" {
		resolvedFormat = "auto"
	}

	if form.SourceType == "local" && !services.From(r).Security.IsLocalPathAllowed(resolvedPath) {
		return web.Invalid("path", "This local path is outside the allowed directories configured in DUCKLENS_ALLOWED_DIRS.")
	}

	if form.SourceType == "local" {
		isDirectory := false
		if info, statErr := os.Stat(resolvedPath); statErr == nil && info.IsDir() {
			isDirectory = true
		}

		if resolvedFormat == "auto" || isDirectory {
			detectedFormat, normalizedPath, detectErr := duckengine.DetectLocalFormat(resolvedPath)
			if resolvedFormat == "auto" {
				if detectErr != nil {
					return web.Invalid("path", detectErr.Error())
				}
				resolvedFormat = detectedFormat
				resolvedPath = normalizedPath
			} else if detectErr == nil && detectedFormat == resolvedFormat {
				resolvedPath = normalizedPath
			}
		}

		if !services.From(r).Security.IsLocalPathAllowed(resolvedPath) {
			return web.Invalid("path", "This local path is outside the allowed directories configured in DUCKLENS_ALLOWED_DIRS.")
		}
	} else if resolvedFormat == "auto" {
		lower := strings.ToLower(resolvedPath)
		switch {
		case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".tsv"), strings.HasSuffix(lower, ".csv.gz"):
			resolvedFormat = "csv"
		case strings.HasSuffix(lower, ".metadata.json"):
			resolvedFormat = "iceberg"
		default:
			resolvedFormat = "parquet"
		}
	}

	exists, err := model.Query[models.DataSource]().
		Where("user_id", "=", user.ID).
		Where("name", "=", name).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A data source with this name already exists.")
	}

	if form.S3ProfileID != nil {
		owned, err := model.Query[models.S3Profile]().
			Where("id", "=", *form.S3ProfileID).
			Where("user_id", "=", user.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !owned {
			return web.Invalid("s3_profile_id", "Selected S3 profile was not found.")
		}
	}

	if form.WorkspaceID != nil {
		owned, err := model.Query[models.Workspace]().
			Where("id", "=", *form.WorkspaceID).
			Where("user_id", "=", user.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !owned {
			return web.Invalid("workspace_id", "Selected workspace was not found.")
		}
	}

	opts := duckengine.SourceOptions{
		Delimiter:        form.Delimiter,
		Header:           form.Header,
		IgnoreErrors:     form.IgnoreErrors,
		HivePartitioning: form.HivePartitioning,
		UnionByName:      form.UnionByName,
	}
	optsBytes, _ := json.Marshal(opts)

	src := models.DataSource{
		UserID:      user.ID,
		WorkspaceID: form.WorkspaceID,
		Name:        name,
		Path:        resolvedPath,
		SourceType:  form.SourceType,
		Format:      resolvedFormat,
		S3ProfileID: form.S3ProfileID,
		OptionsJSON: string(optsBytes),
	}
	if err := model.Create(r, &src); err != nil {
		return web.Fail(err)
	}

	return web.Created(src)
}

func Destroy(r *web.Request) *web.Response {
	src, err := model.FromRoute[models.DataSource](r, "source")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteDataSource(&src)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &src); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
