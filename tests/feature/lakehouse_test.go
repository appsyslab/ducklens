package feature_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/appsyslab/ducklens/database/factories"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/tests"
)

func TestCreateSourceAutoDetectsDeltaAndIcebergWithAllowedDirs(t *testing.T) {
	allowedDir := t.TempDir()
	disallowedDir := t.TempDir()

	// Create a local Delta Lake directory inside allowedDir.
	deltaDir := filepath.Join(allowedDir, "orders_delta")
	deltaLogDir := filepath.Join(deltaDir, "_delta_log")
	if err := os.MkdirAll(deltaLogDir, 0o755); err != nil {
		t.Fatalf("mkdir delta log: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deltaLogDir, "00000000000000000000.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write delta commit: %v", err)
	}

	// Create a local Iceberg directory without version-hint.text inside allowedDir.
	icebergDir := filepath.Join(allowedDir, "events_iceberg")
	icebergMetaDir := filepath.Join(icebergDir, "metadata")
	if err := os.MkdirAll(icebergMetaDir, 0o755); err != nil {
		t.Fatalf("mkdir iceberg metadata: %v", err)
	}
	if err := os.WriteFile(filepath.Join(icebergMetaDir, "v1.metadata.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write v1 metadata: %v", err)
	}
	if err := os.WriteFile(filepath.Join(icebergMetaDir, "v2.metadata.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write v2 metadata: %v", err)
	}

	// Create a Delta directory inside disallowedDir to verify DUCKLENS_ALLOWED_DIRS enforcement.
	blockedDelta := filepath.Join(disallowedDir, "secret_delta")
	if err := os.MkdirAll(filepath.Join(blockedDelta, "_delta_log"), 0o755); err != nil {
		t.Fatalf("mkdir blocked delta: %v", err)
	}
	if err := os.WriteFile(filepath.Join(blockedDelta, "_delta_log", "00000000000000000000.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write blocked delta commit: %v", err)
	}

	client := tests.New(t, laraveltest.Env(map[string]string{
		"DUCKLENS_ALLOWED_DIRS": allowedDir,
	}))
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	// 1. Auto-detect Delta Lake table root
	resDelta := authed.PostJSON("/sources", map[string]any{
		"name":        "orders_delta",
		"path":        deltaDir,
		"source_type": "local",
		"format":      "auto",
	}).AssertCreated()

	var createdDelta models.DataSource
	if err := json.Unmarshal([]byte(resDelta.Body), &createdDelta); err != nil {
		t.Fatalf("decode delta source: %v", err)
	}
	if createdDelta.Format != "delta" || createdDelta.Path != deltaDir {
		t.Fatalf("expected delta source (%q, %q), got (%q, %q)", "delta", deltaDir, createdDelta.Format, createdDelta.Path)
	}

	// 2. Omitted format defaults to auto; passing _delta_log normalizes to parent table root
	resDeltaLog := authed.PostJSON("/sources", map[string]any{
		"name":        "orders_delta_from_log",
		"path":        deltaLogDir,
		"source_type": "local",
	}).AssertCreated()

	var createdDeltaFromLog models.DataSource
	if err := json.Unmarshal([]byte(resDeltaLog.Body), &createdDeltaFromLog); err != nil {
		t.Fatalf("decode delta-from-log source: %v", err)
	}
	if createdDeltaFromLog.Format != "delta" || createdDeltaFromLog.Path != deltaDir {
		t.Fatalf("expected normalized delta (%q, %q), got (%q, %q)", "delta", deltaDir, createdDeltaFromLog.Format, createdDeltaFromLog.Path)
	}

	// 3. Auto-detect Iceberg table without version-hint.text resolves to latest metadata JSON
	resIceberg := authed.PostJSON("/sources", map[string]any{
		"name":        "events_iceberg",
		"path":        icebergDir,
		"source_type": "local",
		"format":      "auto",
	}).AssertCreated()

	var createdIceberg models.DataSource
	if err := json.Unmarshal([]byte(resIceberg.Body), &createdIceberg); err != nil {
		t.Fatalf("decode iceberg source: %v", err)
	}
	wantMeta := filepath.Join(icebergMetaDir, "v2.metadata.json")
	if createdIceberg.Format != "iceberg" || createdIceberg.Path != wantMeta {
		t.Fatalf("expected iceberg (%q, %q), got (%q, %q)", "iceberg", wantMeta, createdIceberg.Format, createdIceberg.Path)
	}

	// 4. Disallowed directory is rejected even with format="auto"
	authed.PostJSON("/sources", map[string]any{
		"name":        "blocked_delta",
		"path":        blockedDelta,
		"source_type": "local",
		"format":      "auto",
	}).AssertUnprocessable()
}

func TestZipUploadDeltaIcebergMixedAndZipSlipRejection(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	authed := client.ActingAs(&user)

	wsRes := authed.PostJSON("/workspaces", map[string]any{
		"name": "Lakehouse Lab",
	}).AssertCreated()
	var ws models.Workspace
	if err := json.Unmarshal([]byte(wsRes.Body), &ws); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}

	// 1. Mixed archive: nested Delta table + nested Iceberg table + standalone CSV + __MACOSX noise
	mixedZip := buildZipArchive(t, []zipEntrySpec{
		{name: "__MACOSX/orders_delta/_delta_log/._00000000000000000000.json", content: "junk"},
		{name: "orders_delta/_delta_log/00000000000000000000.json", content: `{}`},
		{name: "orders_delta/part-00000.parquet", content: "PAR1"},
		{name: "events_iceberg/metadata/v1.metadata.json", content: `{}`},
		{name: "events_iceberg/data/00000.parquet", content: "PAR1"},
		{name: "extra/notes.csv", content: "id,note\n1,hello\n"},
	})

	ct, body := buildZipMultipart(t, ws.ID, "lakehouse_bundle.zip", mixedZip)
	uploadRes := authed.PostBody("/sources/upload-zip", ct, body).AssertCreated()
	var payload struct {
		ExtractedCount int                 `json:"extracted_count"`
		Sources        []models.DataSource `json:"sources"`
	}
	if err := json.Unmarshal([]byte(uploadRes.Body), &payload); err != nil {
		t.Fatalf("decode mixed zip response: %v", err)
	}
	if payload.ExtractedCount != 3 || len(payload.Sources) != 3 {
		t.Fatalf("expected exactly 3 sources (delta + iceberg + csv, no duplicate parquet files), got %+v", payload)
	}

	byFormat := make(map[string]models.DataSource, 3)
	for _, s := range payload.Sources {
		byFormat[s.Format] = s
	}
	if _, ok := byFormat["delta"]; !ok {
		t.Fatalf("expected delta source in %+v", payload.Sources)
	}
	icebergSrc, ok := byFormat["iceberg"]
	if !ok {
		t.Fatalf("expected iceberg source in %+v", payload.Sources)
	}
	if !strings.HasSuffix(icebergSrc.Path, filepath.Join("metadata", "v1.metadata.json")) {
		t.Fatalf("expected iceberg source path to resolve to v1.metadata.json, got %q", icebergSrc.Path)
	}
	if _, ok := byFormat["csv"]; !ok {
		t.Fatalf("expected standalone csv source in %+v", payload.Sources)
	}

	// 2. Archive-root Delta table derives alias from ZIP filename
	rootDeltaZip := buildZipArchive(t, []zipEntrySpec{
		{name: "_delta_log/00000000000000000000.json", content: `{}`},
		{name: "part-00000.parquet", content: "PAR1"},
	})
	rootCT, rootBody := buildZipMultipart(t, ws.ID, "customer_ledger.zip", rootDeltaZip)
	rootRes := authed.PostBody("/sources/upload-zip", rootCT, rootBody).AssertCreated()
	var rootPayload struct {
		ExtractedCount int                 `json:"extracted_count"`
		Sources        []models.DataSource `json:"sources"`
	}
	if err := json.Unmarshal([]byte(rootRes.Body), &rootPayload); err != nil {
		t.Fatalf("decode root delta zip response: %v", err)
	}
	if rootPayload.ExtractedCount != 1 || rootPayload.Sources[0].Format != "delta" || rootPayload.Sources[0].Name != "customer_ledger" {
		t.Fatalf("unexpected archive-root delta upload result: %+v", rootPayload)
	}

	// 3. Zip-Slip path traversal archive is rejected with 422
	zipSlip := buildZipArchive(t, []zipEntrySpec{
		{name: "../escape.csv", content: "a,b\n1,2\n"},
	})
	slipCT, slipBody := buildZipMultipart(t, ws.ID, "evil.zip", zipSlip)
	authed.PostBody("/sources/upload-zip", slipCT, slipBody).AssertUnprocessable()

	// 4. Symlink entry in ZIP is rejected with 422
	symlinkZip := buildZipArchive(t, []zipEntrySpec{
		{name: "link.csv", content: "/etc/passwd", mode: os.ModeSymlink | 0o777},
	})
	symCT, symBody := buildZipMultipart(t, ws.ID, "symlink.zip", symlinkZip)
	authed.PostBody("/sources/upload-zip", symCT, symBody).AssertUnprocessable()
}

type zipEntrySpec struct {
	name    string
	content string
	mode    os.FileMode
}

func buildZipArchive(t *testing.T, entries []zipEntrySpec) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", e.name, err)
		}
		if _, err := fw.Write([]byte(e.content)); err != nil {
			t.Fatalf("write zip entry %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return buf.Bytes()
}

func buildZipMultipart(t *testing.T, workspaceID int64, fileName string, zipBytes []byte) (string, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("workspace_id", itoa(workspaceID)); err != nil {
		t.Fatalf("write workspace_id: %v", err)
	}
	part, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(zipBytes); err != nil {
		t.Fatalf("write zip bytes: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	return mw.FormDataContentType(), body.Bytes()
}
