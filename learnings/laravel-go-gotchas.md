# Laravel for Go (`go.laravel.com v0.2.0`) — Learnings & Gotchas

Practical quirks, API signatures, and idioms discovered while building **DuckLens** with Laravel for Go, Inertia.js, React, and TypeScript.

---

## 1. Query Parameters Use `json:"..."` Tags — Not `query:"..."`

**The Quirk:**  
When decoding URL query parameters with `r.Query[T]()` or `r.QueryInto(&dst)`, Laravel for Go matches struct fields using `json` tags—**not** `query` tags.

```go
// WRONG — silently decodes as 0 with no compile or runtime error!
type WorkbenchQuery struct {
	Workspace int64 `query:"workspace"`
}

// RIGHT — decodes /workbench?workspace=42 properly
type WorkbenchQuery struct {
	Workspace int64 `json:"workspace"`
}
```

**Impact:**  
Using `query:"..."` caused workspace switching (`/?workspace=2`) and pagination (`?limit=100&offset=100`) to silently ignore query parameters and fall back to defaults. Always use `json` tags on both `r.Validate`/`r.Bind` body structs and `r.Query` structs.

---

## 2. Multipart File Uploads Must Use `*web.Upload` via `r.Bind`

**The Quirk:**  
Calling Go's standard `r.Request.ParseMultipartForm(...)` directly inside a handler fails with:
`multipart: NextPart: EOF`

This happens because Laravel Go's request middleware parses/handles the multipart body before your handler runs.

**The Idiomatic Pattern:**
1. Bind a `*web.Upload` field via `r.Bind[T]()`.
2. Read the temporary file directly from `form.File.Path()` (avoiding buffering large files in memory).
3. Raise the default 16 MiB upload cap on the route via `.Limits(web.Limits{Uploads: 128 << 20})`.

```go
type UploadZipForm struct {
	File        *web.Upload `json:"file"`
	WorkspaceID *int64      `json:"workspace_id"`
}

// In routes/web.go:
route.Post("/sources/upload-zip", zipuploads.Store).
	Limits(web.Limits{Uploads: 128 << 20}).
	Name("sources.uploadzip")
```

---

## 3. HTTP Response Helpers & Status Codes

- **Setting a custom status code:** Chain `.WithStatus(http.StatusUnprocessableEntity)`, **not** `.Status(...)` (on `*web.Response`, `Status` is an `int` field, not a method).
- **201 Created / 204 No Content:** Prefer `web.Created(val)` and `web.NoContent()`.
- **Generated file downloads (CSV, JSON, Parquet, `.ipynb`):** Use `web.Attachment("export.parquet", bytes.NewReader(data))` — Laravel infers `Content-Type` and sets `Content-Disposition: attachment` automatically. There is no `web.Bytes` helper.

---

## 4. Schema Builder Foreign Keys Infer Table Names

**The Quirk:**  
`table.ForeignID("s3_profile_id").Nullable().Constrained().NullOnDelete()` takes **zero arguments** to `Constrained()`. Passing a table name string like `Constrained("s3_profiles")` fails to compile—Laravel Go infers the target table automatically from the `<singular>_id` column name.

---

## 5. CSRF Protection for `fetch()` vs Inertia

- Inertia requests automatically read the `XSRF-TOKEN` cookie and send the `X-XSRF-TOKEN` header.
- Raw browser `fetch()` calls (used for JSON API endpoints, file uploads, and blob downloads on `web` routes) do **not** read the cookie automatically. Read `XSRF-TOKEN` from `document.cookie`, URL-decode it, and pass `X-XSRF-TOKEN` with `credentials: 'same-origin'`.

---

## 6. Server Port & Host Environment Variables

Laravel for Go reads `SERVER_HOST` (default `127.0.0.1`) and `SERVER_PORT` (default `8000`) from `.env`—not `PORT` or `APP_PORT`. Keep `APP_URL` in sync (e.g., `APP_URL=http://localhost:8002` and `SERVER_PORT=8002`).

---

## 7. Authentication & Public Site Route Names

Laravel Go's built-in auth middleware looks up routes by name:
- `auth.Authenticate{}` redirects unauthenticated visitors to the route named `"login"`.
- `auth.RedirectIfAuthenticated{}` and `auth.RedirectIntendedRoute("dashboard")` redirect signed-in users to the route named `"dashboard"`.

This makes it clean to host public Inertia pages (`route.Inertia("/", "Home")`, `/features`, `/faq`) alongside the protected app at `/workbench` (named `"dashboard"`).

---

## 8. Secret Encryption at Rest (`go.laravel.com/crypt`)

Use `crypt.EncryptString(r, secret)` before persisting credentials (S3 secret keys, session tokens, Databricks PATs) and `crypt.DecryptString(ctx, stored)` when loading them for DuckDB. Always tag secret struct fields with `json:"-"` so they can never leak into Inertia props or JSON API responses.

---

## 9. Testing with `laraveltest` & Model Factories

- **Factories:** Define factories using `factory.New(func(fake *factory.Faker) models.User { ... })` rather than plain functions so `client.Create(factories.User)` can infer the model type.
- **Response body:** `res.Body` is a `string` field, not a `Body()` method.
- **Request payloads:**
  - `client.Post(path, url.Values{...})` for form-encoded requests
  - `client.PostJSON(path, map[string]any{...})` for JSON requests
  - `client.PostBody(path, contentType, rawBytes)` for raw/multipart payloads
- **Always consult the bundled docs first:** The exact Markdown docs for the installed version live inside the Go module cache (`$(go list -m -f '{{.Dir}}' go.laravel.com)/docs/`). Checking them avoids guessing PHP Laravel or other Go framework APIs.
