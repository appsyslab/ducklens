package desktop_test

import (
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var expectedExtensions = []string{
	"parquet",
	"csv",
	"json",
	"ndjson",
	"xlsx",
	"duckdb",
	"sqlite",
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func TestInfoPlistTemplate(t *testing.T) {
	content := readFile(t, "Info.plist.tmpl")
	if !strings.Contains(content, "__VERSION__") {
		t.Fatalf("Info.plist.tmpl must contain __VERSION__ placeholder")
	}
	if !strings.Contains(content, "CFBundleDocumentTypes") {
		t.Fatalf("Info.plist.tmpl must define CFBundleDocumentTypes")
	}
	for _, ext := range expectedExtensions {
		needle := "<string>" + ext + "</string>"
		if !strings.Contains(content, needle) {
			t.Errorf("Info.plist.tmpl missing extension %q (%s)", ext, needle)
		}
	}

	var decoded any
	if err := xml.Unmarshal([]byte(content), &decoded); err != nil {
		t.Fatalf("Info.plist.tmpl is not valid XML: %v", err)
	}
}

func TestLinuxMimeAndDesktop(t *testing.T) {
	mimeXML := readFile(t, "ducklens-mime.xml")
	var decoded any
	if err := xml.Unmarshal([]byte(mimeXML), &decoded); err != nil {
		t.Fatalf("ducklens-mime.xml is not valid XML: %v", err)
	}
	for _, ext := range expectedExtensions {
		glob := `pattern="*.` + ext + `"`
		if !strings.Contains(mimeXML, glob) {
			t.Errorf("ducklens-mime.xml missing glob %s", glob)
		}
	}

	desktop := readFile(t, "ducklens.desktop")
	for _, required := range []string{"[Desktop Entry]", "Name=DuckLens", "Exec=/usr/bin/ducklens", "MimeType="} {
		if !strings.Contains(desktop, required) {
			t.Errorf("ducklens.desktop missing %q", required)
		}
	}
	for _, ext := range []string{"parquet", "csv", "json", "ndjson", "sqlite", "duckdb"} {
		if !strings.Contains(desktop, ext) {
			t.Errorf("ducklens.desktop MimeType missing %q", ext)
		}
	}
	if !strings.Contains(desktop, "spreadsheetml.sheet") {
		t.Errorf("ducklens.desktop MimeType missing xlsx MIME type")
	}
}

func TestWindowsInstallerScript(t *testing.T) {
	iss := readFile(t, "ducklens.iss")
	if !strings.Contains(iss, "__VERSION__") {
		t.Fatalf("ducklens.iss must contain __VERSION__ placeholder")
	}
	for _, ext := range expectedExtensions {
		needle := `Software\Classes\.` + ext + `\OpenWithProgids`
		if !strings.Contains(iss, needle) {
			t.Errorf("ducklens.iss missing file association for .%s", ext)
		}
	}
}

func TestShellScriptsSyntax(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	for _, script := range []string{"build-dmg.sh", "build-universal-dmg.sh", "build-deb.sh", "build-appimage.sh"} {
		cmd := exec.Command(bash, "-n", script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s failed syntax check: %v\n%s", script, err, string(out))
		}
	}
}

func TestBuildAppImageScript(t *testing.T) {
	content := readFile(t, "build-appimage.sh")
	for _, required := range []string{"ducklens.desktop", "ducklens-mime.xml", "AppRun", "appimagetool", "APPIMAGE_EXTRACT_AND_RUN"} {
		if !strings.Contains(content, required) {
			t.Errorf("build-appimage.sh missing %q", required)
		}
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("appimagetool"); err == nil {
		return
	}

	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "ducklens")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	cmd := exec.Command(bash, "build-appimage.sh", "0.4.0", "amd64", fakeBin, tmp)
	cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected build-appimage.sh to fail when appimagetool is missing")
	}
	if !strings.Contains(string(out), "appimagetool") {
		t.Errorf("expected install hint mentioning appimagetool, got:\n%s", string(out))
	}
}

func TestBuildUniversalDmgScript(t *testing.T) {
	content := readFile(t, "build-universal-dmg.sh")
	for _, required := range []string{"lipo -create", "build-dmg.sh", "DMG_ARCH=\"universal\""} {
		if !strings.Contains(content, required) {
			t.Errorf("build-universal-dmg.sh missing %q", required)
		}
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	cmd := exec.Command(bash, "build-universal-dmg.sh")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected build-universal-dmg.sh to fail with missing arguments")
	}
	if !strings.Contains(string(out), "Usage:") {
		t.Errorf("expected usage message, got:\n%s", string(out))
	}
}
