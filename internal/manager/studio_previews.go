package manager

// Stasharr: one ZIP of a studio's generated previews (thumbnail sheets,
// video previews, animated previews and GIFs), packed in the background
// and kept for a day.

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
)

// PreviewKinds says what goes in a previews ZIP.
type PreviewKinds struct {
	Sprites bool // thumbnail sheets
	Videos  bool // video previews (MP4)
	Webps   bool // animated previews (WebP)
	GIFs    bool // GIFs made from the video previews
}

// Any tells whether anything was picked.
func (k PreviewKinds) Any() bool { return k.Sprites || k.Videos || k.Webps || k.GIFs }

// PreviewScene is a scene to pack: its title and its generated files' name.
type PreviewScene struct {
	ID    int
	Title string
	Hash  string
}

// PreviewZip is how packing a previews ZIP is going.
type PreviewZip struct {
	Status   string // "running", "done" or "failed"
	Done     int
	Total    int
	Files    int
	Missing  int
	Size     int64
	Name     string // the name to download it as
	Error    string
	At       time.Time
	filePath string
}

var previewZips sync.Map // key -> *PreviewZip

// how long a finished ZIP is kept
const previewZipKeep = 24 * time.Hour

// PreviewZipFor is the latest previews ZIP for a key, or nil.
func PreviewZipFor(key string) *PreviewZip {
	v, ok := previewZips.Load(key)
	if !ok {
		return nil
	}
	z := *v.(*PreviewZip)
	if z.Status == "done" {
		if _, err := os.Stat(z.filePath); err != nil {
			return nil
		}
	}
	return &z
}

// PreviewZipPath is where a finished previews ZIP is, and its download
// name.
func PreviewZipPath(key string) (string, string, bool) {
	z := PreviewZipFor(key)
	if z == nil || z.Status != "done" {
		return "", "", false
	}
	return z.filePath, z.Name, true
}

func previewZipDir() string {
	return filepath.Join(GetInstance().Config.GetGeneratedPath(), "preview_zips")
}

// clearOldPreviewZips removes ZIPs older than a day.
func clearOldPreviewZips() {
	dir := previewZipDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && time.Since(info.ModTime()) > previewZipKeep {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// StartPreviewZip packs the previews of scenes into a ZIP in the
// background. key tells whose it is (a studio and an account), name is
// what the ZIP is called.
func StartPreviewZip(ctx context.Context, key, name string, scenes []PreviewScene, kinds PreviewKinds) (int, error) {
	if !kinds.Any() {
		return 0, errors.New("pick something to download")
	}
	if len(scenes) == 0 {
		return 0, errors.New("no scenes to download")
	}
	if z := PreviewZipFor(key); z != nil && z.Status == "running" {
		return 0, errors.New("already packing these previews")
	}

	mgr := GetInstance()
	dir := previewZipDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, err
	}
	clearOldPreviewZips()

	safeKey := strings.NewReplacer("|", "-", "/", "-").Replace(key)
	out := filepath.Join(dir, fmt.Sprintf("%s-%d.zip", safeKey, time.Now().Unix()))
	zipName := SafeFileName(name) + " - previews.zip"

	set := func(z PreviewZip) {
		z.At = time.Now()
		z.Name = zipName
		z.filePath = out
		previewZips.Store(key, &z)
	}
	set(PreviewZip{Status: "running", Total: len(scenes)})

	sort.SliceStable(scenes, func(a, b int) bool {
		return strings.ToLower(scenes[a].Title) < strings.ToLower(scenes[b].Title)
	})

	return mgr.JobManager.Add(ctx, "Packing the previews of "+name, job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		progress.SetTotal(len(scenes))
		z, err := packPreviews(ctx, out, scenes, kinds, func(z PreviewZip) {
			progress.SetProcessed(z.Done)
			set(z)
		})
		if err != nil {
			_ = os.Remove(out)
			logger.Warnf("[previews] %s: %v", name, err)
			set(PreviewZip{Status: "failed", Error: err.Error(), Total: len(scenes)})
			return nil
		}
		z.Status = "done"
		set(z)
		logger.Infof("[previews] packed %d file(s) for %s (%d missing)", z.Files, name, z.Missing)
		// the previous ZIPs of this key are no longer needed
		if old, _ := filepath.Glob(filepath.Join(dir, safeKey+"-*.zip")); len(old) > 0 {
			for _, f := range old {
				if f != out {
					_ = os.Remove(f)
				}
			}
		}
		return nil
	})), nil
}

func packPreviews(ctx context.Context, out string, scenes []PreviewScene, kinds PreviewKinds, report func(PreviewZip)) (PreviewZip, error) {
	z := PreviewZip{Status: "running", Total: len(scenes)}
	f, err := os.Create(out)
	if err != nil {
		return z, err
	}
	defer f.Close()
	w := zip.NewWriter(f)

	paths := GetInstance().Paths.Scene
	used := map[string]bool{}
	var missing []string

	// previews are already compressed: stored as they are, quickly
	add := func(src, folder, base, ext string) error {
		name := folder + "/" + base + ext
		for i := 2; used[strings.ToLower(name)]; i++ {
			name = fmt.Sprintf("%s/%s (%d)%s", folder, base, i, ext)
		}
		used[strings.ToLower(name)] = true
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		info, err := in.Stat()
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = name
		h.Method = zip.Store
		dst, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := io.Copy(dst, in); err != nil {
			return err
		}
		z.Files++
		return nil
	}

	for i, s := range scenes {
		if job.IsCancelled(ctx) {
			return z, errors.New("stopped")
		}
		base := SafeFileName(s.Title)
		if strings.TrimSpace(s.Title) == "" {
			base = fmt.Sprintf("Scene %d", s.ID)
		}
		var lacks []string
		try := func(ok bool, path, folder, ext, what string) error {
			if !ok {
				return nil
			}
			if _, err := os.Stat(path); err != nil {
				lacks = append(lacks, what)
				return nil
			}
			return add(path, folder, base, ext)
		}
		if s.Hash == "" {
			missing = append(missing, base+": no file")
		} else {
			if err := try(kinds.Sprites, paths.GetSpriteImageFilePath(s.Hash), "Thumbnail sheets", ".jpg", "thumbnail sheet"); err != nil {
				return z, err
			}
			if err := try(kinds.Videos, paths.GetVideoPreviewPath(s.Hash), "Video previews", ".mp4", "video preview"); err != nil {
				return z, err
			}
			if err := try(kinds.Webps, paths.GetWebpPreviewPath(s.Hash), "Animated previews", ".webp", "animated preview"); err != nil {
				return z, err
			}
			if kinds.GIFs {
				gif, err := PreviewGIF(ctx, paths.GetVideoPreviewPath(s.Hash))
				switch {
				case errors.Is(err, os.ErrNotExist):
					lacks = append(lacks, "GIF (no video preview)")
				case err != nil:
					logger.Warnf("[previews] GIF for scene %d: %v", s.ID, err)
					lacks = append(lacks, "GIF (could not be made)")
				default:
					if err := add(gif, "GIFs", base, ".gif"); err != nil {
						return z, err
					}
				}
			}
			if len(lacks) > 0 {
				missing = append(missing, base+": "+strings.Join(lacks, ", "))
			}
		}
		z.Done = i + 1
		z.Missing = len(missing)
		if st, err := f.Stat(); err == nil {
			z.Size = st.Size()
		}
		report(z)
	}

	if len(missing) > 0 {
		txt := "Not generated yet, so not in this ZIP. Generate them (Tasks > Generate) and download again.\n\n" + strings.Join(missing, "\n") + "\n"
		dst, err := w.Create("Not included.txt")
		if err != nil {
			return z, err
		}
		if _, err := io.WriteString(dst, txt); err != nil {
			return z, err
		}
	}
	if err := w.Close(); err != nil {
		return z, err
	}
	if st, err := f.Stat(); err == nil {
		z.Size = st.Size()
	}
	if z.Files == 0 {
		return z, errors.New("none of these scenes have the picked previews generated yet")
	}
	return z, nil
}
