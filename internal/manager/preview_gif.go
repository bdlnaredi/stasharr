package manager

// Stasharr: a GIF of a scene's video preview, for downloads.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// one GIF is made at a time for each scene
var gifLocks sync.Map

// SafeFileName makes a name safe for a file on any system.
func SafeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if len([]rune(name)) > 120 {
		name = string([]rune(name)[:120])
	}
	name = strings.TrimRight(name, ". ")
	if name == "" {
		name = "untitled"
	}
	return name
}

// PreviewGIF makes a GIF of a scene's video preview, next to it, and keeps
// it until the preview changes.
func PreviewGIF(ctx context.Context, preview string) (string, error) {
	src, err := os.Stat(preview)
	if err != nil {
		return "", err
	}
	out := strings.TrimSuffix(preview, filepath.Ext(preview)) + ".gif"
	if st, err := os.Stat(out); err == nil && !st.ModTime().Before(src.ModTime()) && st.Size() > 0 {
		return out, nil
	}

	lock, _ := gifLocks.LoadOrStore(out, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	// made while waiting
	if st, err := os.Stat(out); err == nil && !st.ModTime().Before(src.ModTime()) && st.Size() > 0 {
		return out, nil
	}

	ff := GetInstance().FFMpeg
	if ff == nil {
		return "", errors.New("ffmpeg not available")
	}
	tmp := out + ".tmp.gif"
	// a palette made from the preview itself keeps the colours right
	args := []string{
		"-hide_banner", "-nostats", "-v", "error", "-y",
		"-i", preview,
		"-vf", "fps=12,scale='min(480,iw)':-2:flags=lanczos,split[a][b];[a]palettegen=max_colors=192:stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle",
		"-loop", "0",
		tmp,
	}
	cmd := ff.Command(context.WithoutCancel(ctx), args)
	if msg, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(msg)))
	}
	if err := os.Rename(tmp, out); err != nil {
		return "", err
	}
	return out, nil
}
