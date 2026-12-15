package datasources

import (
	"encoding/json"
	"net"
	"net/http"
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
	WorkspaceID       *int64 `json:"workspace_id"`
	Name              string `json:"name"`
	Path              string `json:"path"`
	SourceType        string `json:"source_type"`
	Format            string `json:"format"`
	S3ProfileID       *int64 `json:"s3_profile_id"`
	Delimiter         string `json:"delimiter"`
	Header            *bool  `json:"header"`
	IgnoreErrors      bool   `json:"ignore_errors"`
	HivePartitioning  bool   `json:"hive_partitioning"`
	UnionByName       bool   `json:"union_by_name"`
	JSONFormat        string `json:"json_format"`
	MaximumObjectSize int64  `json:"maximum_object_size"`
	Sheet             string `json:"sheet"`
	AllVarchar        bool   `json:"all_varchar"`
	ReadOnly          *bool  `json:"read_only"`
}

func (f *CreateSource) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Path, rule.Required, rule.Max(2048)),
		rule.Field(&f.SourceType, rule.Required, rule.In("local", "s3")),
		rule.Field(&f.Format, rule.In("", "auto", "parquet", "csv", "delta", "iceberg", "json", "xlsx", "duckdb", "sqlite")),
		rule.Field(&f.JSONFormat, rule.In("", "auto", "newline_delimited", "array", "unstructured")),
		rule.Field(&f.Sheet, rule.Max(128)),
	)
}

type UpdateSource struct {
	Delimiter         *string `json:"delimiter"`
	Header            *bool   `json:"header"`
	IgnoreErrors      *bool   `json:"ignore_errors"`
	HivePartitioning  *bool   `json:"hive_partitioning"`
	UnionByName       *bool   `json:"union_by_name"`
	JSONFormat        *string `json:"json_format"`
	MaximumObjectSize *int64  `json:"maximum_object_size"`
	Sheet             *string `json:"sheet"`
	AllVarchar        *bool   `json:"all_varchar"`
	ReadOnly          *bool   `json:"read_only"`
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
	if duckengine.IsReservedSourceName(name) {
		return web.Invalid("name", `The name "ws" is reserved for the active workspace catalog.`)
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
		case strings.HasSuffix(lower, ".metadata.json"):
			resolvedFormat = "iceberg"
		case strings.HasSuffix(lower, ".csv"), strings.HasSuffix(lower, ".tsv"), strings.HasSuffix(lower, ".csv.gz"):
			resolvedFormat = "csv"
		case strings.HasSuffix(lower, ".json.gz"), strings.HasSuffix(lower, ".jsonl"), strings.HasSuffix(lower, ".ndjson"), strings.HasSuffix(lower, ".json"):
			resolvedFormat = "json"
		case strings.HasSuffix(lower, ".xlsx"):
			resolvedFormat = "xlsx"
		default:
			resolvedFormat = "parquet"
		}
	}

	if duckengine.IsAttachedDBFormat(resolvedFormat) {
		if form.SourceType != "local" {
			return web.Invalid("format", "DuckDB and SQLite database attach is only supported for local files.")
		}
		if form.ReadOnly != nil && !*form.ReadOnly && !isDBWriteAllowed(r.Request) {
			return web.Invalid("read_only", "Read-write database attach is restricted to loopback connections unless DUCKLENS_ALLOW_DB_WRITE=true is set.")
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

	readOnly := form.ReadOnly
	if duckengine.IsAttachedDBFormat(resolvedFormat) && readOnly == nil {
		defaultRO := true
		readOnly = &defaultRO
	}

	opts := duckengine.SourceOptions{
		Delimiter:         form.Delimiter,
		Header:            form.Header,
		IgnoreErrors:      form.IgnoreErrors,
		HivePartitioning:  form.HivePartitioning,
		UnionByName:       form.UnionByName,
		JSONFormat:        strings.ToLower(strings.TrimSpace(form.JSONFormat)),
		MaximumObjectSize: form.MaximumObjectSize,
		Sheet:             strings.TrimSpace(form.Sheet),
		AllVarchar:        form.AllVarchar,
		ReadOnly:          readOnly,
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

func Update(r *web.Request) *web.Response {
	src, err := model.FromRoute[models.DataSource](r, "source")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateDataSource(&src)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[UpdateSource]()
	if err != nil {
		return web.Fail(err)
	}

	opts := duckengine.ParseOptions(src.OptionsJSON)
	if form.Delimiter != nil {
		opts.Delimiter = *form.Delimiter
	}
	if form.Header != nil {
		v := *form.Header
		opts.Header = &v
	}
	if form.IgnoreErrors != nil {
		opts.IgnoreErrors = *form.IgnoreErrors
	}
	if form.HivePartitioning != nil {
		opts.HivePartitioning = *form.HivePartitioning
	}
	if form.UnionByName != nil {
		opts.UnionByName = *form.UnionByName
	}
	if form.JSONFormat != nil {
		jf := strings.ToLower(strings.TrimSpace(*form.JSONFormat))
		switch jf {
		case "", "auto", "newline_delimited", "array", "unstructured":
			opts.JSONFormat = jf
		default:
			return web.Invalid("json_format", "JSON format must be auto, newline_delimited, array, or unstructured.")
		}
	}
	if form.MaximumObjectSize != nil {
		if *form.MaximumObjectSize < 0 {
			return web.Invalid("maximum_object_size", "Maximum object size must be zero or greater.")
		}
		opts.MaximumObjectSize = *form.MaximumObjectSize
	}
	if form.Sheet != nil {
		s := strings.TrimSpace(*form.Sheet)
		if len(s) > 128 {
			return web.Invalid("sheet", "Sheet name must be 128 characters or fewer.")
		}
		opts.Sheet = s
	}
	if form.AllVarchar != nil {
		opts.AllVarchar = *form.AllVarchar
	}
	if form.ReadOnly != nil {
		if duckengine.IsAttachedDBFormat(src.Format) && !*form.ReadOnly && !isDBWriteAllowed(r.Request) {
			return web.Invalid("read_only", "Read-write database attach is restricted to loopback connections unless DUCKLENS_ALLOW_DB_WRITE=true is set.")
		}
		v := *form.ReadOnly
		opts.ReadOnly = &v
	}

	optsBytes, _ := json.Marshal(opts)
	src.OptionsJSON = string(optsBytes)
	if err := model.Save(r, &src); err != nil {
		return web.Fail(err)
	}

	return web.JSON(src)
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

func isDBWriteAllowed(req *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("DUCKLENS_ALLOW_DB_WRITE")), "true") {
		return true
	}
	return isLoopbackRequest(req)
}

func isLoopbackRequest(req *http.Request) bool {
	if req == nil {
		return false
	}
	if !isLoopbackAddr(req.RemoteAddr) {
		return false
	}
	if xff := strings.TrimSpace(req.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if !isLoopbackAddr(first) {
			return false
		}
	}
	return true
}

func isLoopbackAddr(addr string) bool {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return false
	}
	host := raw
	if h, _, err := net.SplitHostPort(raw); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
