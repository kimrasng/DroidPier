package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StudioPluginName is the file name of the Android Studio plugin in the release directory.
const StudioPluginName = "droidpier-studio.zip"

// registerStudioPlugin serves the Android Studio plugin the installers add to
// every detected Android Studio. Like the CLI binaries it is public and holds no secret.
func (s *server) registerStudioPlugin(mux *http.ServeMux) {
	mux.HandleFunc("GET /download/"+StudioPluginName, s.downloadStudioPlugin)
	mux.HandleFunc("GET /download/"+StudioPluginName+".sha256", s.downloadStudioPlugin)
}

func (s *server) downloadStudioPlugin(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.ReleaseDir, StudioPluginName)
	file, err := os.Open(path)
	if err != nil {
		http.Error(w, fmt.Sprintf("이 서버에 Android Studio 플러그인이 없습니다. 관리자는 %s 파일을 준비하세요.", path), http.StatusNotFound)
		return
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		http.Error(w, "플러그인 파일을 열 수 없습니다.", http.StatusInternalServerError)
		return
	}
	if strings.HasSuffix(r.URL.Path, ".sha256") {
		hash := sha256.New()
		if _, err := io.Copy(hash, file); err != nil {
			http.Error(w, "체크섬을 계산하지 못했습니다.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, hex.EncodeToString(hash.Sum(nil)))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+StudioPluginName+`"`)
	http.ServeContent(w, r, "", time.Time{}, file)
}
