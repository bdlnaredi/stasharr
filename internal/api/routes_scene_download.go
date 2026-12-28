package api

// Stasharr: download a scene's generated files from its page: the video
// preview, the animated preview, the preview as a GIF, the thumbnail sheet
// and the cover.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/access"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
)

// downloadName is a safe file name for a scene's download.
func downloadName(s *models.Scene, what, ext string) string {
	name := strings.TrimSpace(s.GetTitle())
	if name == "" {
		name = fmt.Sprintf("scene %d", s.ID)
	}
	return fmt.Sprintf("%s - %s%s", manager.SafeFileName(name), what, ext)
}

func setDownloadName(w http.ResponseWriter, name string) {
	ascii := strings.Map(func(r rune) rune {
		if r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(name)))
}

func (rs sceneRoutes) Download(w http.ResponseWriter, r *http.Request) {
	scene := r.Context().Value(sceneKey).(*models.Scene)
	if p := access.FromContext(r.Context()); !p.CanDownload() {
		http.Error(w, "downloads are not allowed for this account", http.StatusForbidden)
		return
	}
	hash := scene.GetHash(config.GetInstance().GetVideoFileNamingAlgorithm())
	paths := manager.GetInstance().Paths.Scene

	serve := func(path, what, ext string) {
		if _, err := os.Stat(path); err != nil {
			http.Error(w, "not made yet: generate it first", http.StatusNotFound)
			return
		}
		setDownloadName(w, downloadName(scene, what, ext))
		http.ServeFile(w, r, path)
	}

	switch chi.URLParam(r, "kind") {
	case "preview":
		serve(paths.GetVideoPreviewPath(hash), "preview", ".mp4")
	case "webp":
		serve(paths.GetWebpPreviewPath(hash), "animated preview", ".webp")
	case "sprite":
		serve(paths.GetSpriteImageFilePath(hash), "thumbnails", ".jpg")
	case "gif":
		path, err := manager.PreviewGIF(r.Context(), paths.GetVideoPreviewPath(hash))
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, "make the video preview first: the GIF is made from it", http.StatusNotFound)
			return
		}
		if err != nil {
			logger.Errorf("[download] making GIF for scene %d: %v", scene.ID, err)
			http.Error(w, "could not make the GIF", http.StatusInternalServerError)
			return
		}
		serve(path, "preview", ".gif")
	case "cover":
		var img []byte
		if err := rs.withReadTxn(r, func(ctx context.Context) error {
			var err error
			img, err = rs.sceneFinder.GetCover(ctx, scene.ID)
			return err
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if len(img) == 0 {
			http.Error(w, "the scene has no cover", http.StatusNotFound)
			return
		}
		ct := http.DetectContentType(img)
		ext := ".jpg"
		switch ct {
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/gif":
			ext = ".gif"
		}
		setDownloadName(w, downloadName(scene, "cover", ext))
		w.Header().Set("Content-Type", ct)
		_, _ = w.Write(img)
	default:
		http.Error(w, "unknown download", http.StatusNotFound)
	}
}
