package web

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioPluginDownload(t *testing.T) {
	s := &server{Config: Config{ReleaseDir: t.TempDir()}}
	mux := http.NewServeMux()
	s.registerStudioPlugin(mux)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	if rec := get("/download/droidpier-studio.zip"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), StudioPluginName) {
		t.Fatalf("missing plugin: %d %q", rec.Code, rec.Body.String())
	}
	if rec := get("/download/droidpier-studio.zip.sha256"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing plugin checksum: %d", rec.Code)
	}

	zip := []byte("PK\x03\x04 plugin")
	if err := os.WriteFile(filepath.Join(s.ReleaseDir, StudioPluginName), zip, 0600); err != nil {
		t.Fatal(err)
	}
	rec := get("/download/droidpier-studio.zip")
	if rec.Code != http.StatusOK || rec.Body.String() != string(zip) || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("plugin: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	sum := sha256.Sum256(zip)
	if rec := get("/download/droidpier-studio.zip.sha256"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum: %d %q", rec.Code, rec.Body.String())
	}
}
