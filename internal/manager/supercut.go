package manager

// Stasharr: a performer supercut, a "best of" made from the best moments of
// all a performer's scenes. It plays straight away as a list of moments
// (nothing is copied), and can be made into one video to download.
//
// Moments are the scenes' markers; a scene without markers gives the parts
// its reels were made from, or failing that a moment a third of the way in.
// Better scenes come first (rating, O count, plays), and the scenes take
// turns so no one scene fills the supercut.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

const (
	supercutPerScene    = 3
	supercutDefaultClip = 25.0
	supercutMinClip     = 8.0
	supercutMaxClip     = 60.0
	// SupercutDefaultMinutes is how long a supercut is unless asked.
	SupercutDefaultMinutes = 10
	// SupercutMaxMinutes is the longest a supercut can be.
	SupercutMaxMinutes = 60
)

// SupercutClip is one moment of a supercut.
type SupercutClip = TVProgramme

type supercutCandidate struct {
	start, end float64 // scene time
	title      string
}

// PerformerSupercut picks the moments of a performer's supercut, as long as
// asked (in minutes). Only scenes the viewer may see are used.
func PerformerSupercut(ctx context.Context, performerID int, minutes int) ([]SupercutClip, error) {
	if minutes <= 0 {
		minutes = SupercutDefaultMinutes
	}
	minutes = min(minutes, SupercutMaxMinutes)
	budget := float64(minutes) * 60

	r := GetInstance().Repository
	var clips []SupercutClip
	err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		all := -1
		res, err := r.Scene.Query(ctx, models.SceneQueryOptions{
			QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: &all}},
			SceneFilter: &models.SceneFilterType{Performers: &models.MultiCriterionInput{
				Value: []string{strconv.Itoa(performerID)}, Modifier: models.CriterionModifierIncludes,
			}},
		})
		if err != nil {
			return err
		}

		// the scenes, with their files; FindMany leaves out what the
		// viewer's tier hides
		var scenes []*models.Scene
		for i := 0; i < len(res.IDs); i += 500 {
			found, err := r.Scene.FindMany(ctx, res.IDs[i:min(i+500, len(res.IDs))])
			if err != nil {
				return err
			}
			for _, s := range found {
				if s == nil {
					continue
				}
				if err := s.LoadPrimaryFile(ctx, r.File); err != nil {
					return err
				}
				vf := s.Files.Primary()
				if vf == nil || vf.IsAudioOnly() || vf.Duration < 30 {
					continue
				}
				scenes = append(scenes, s)
			}
		}
		if len(scenes) == 0 {
			return nil
		}

		ids := make([]int, len(scenes))
		for i, s := range scenes {
			ids[i] = s.ID
		}
		reels, err := sqlite.ReelSegmentsForScenes(ctx, ids)
		if err != nil {
			return err
		}

		// better scenes first
		score := func(s *models.Scene) float64 {
			v := 0.0
			if s.Rating != nil {
				v += float64(*s.Rating)
			}
			return v
		}
		oCounts := map[int]int{}
		plays := map[int]int{}
		for _, s := range scenes {
			if n, err := r.Scene.GetOCount(ctx, s.ID); err == nil {
				oCounts[s.ID] = n
			}
			if n, err := r.Scene.CountViews(ctx, s.ID); err == nil {
				plays[s.ID] = n
			}
		}
		sort.SliceStable(scenes, func(a, b int) bool {
			sa := score(scenes[a]) + float64(oCounts[scenes[a].ID])*15 + math.Min(float64(plays[scenes[a].ID]), 20)*2
			sb := score(scenes[b]) + float64(oCounts[scenes[b].ID])*15 + math.Min(float64(plays[scenes[b].ID]), 20)*2
			return sa > sb
		})

		// each scene's moments
		moments := map[int][]supercutCandidate{}
		for _, s := range scenes {
			length := s.Files.Primary().Duration
			if _, l, ok := s.PartWindow(); ok {
				length = l
			}
			markers, err := r.SceneMarker.FindBySceneID(ctx, s.ID)
			if err != nil {
				return err
			}
			var list []supercutCandidate
			sort.Slice(markers, func(a, b int) bool { return markers[a].Seconds < markers[b].Seconds })
			for _, m := range markers {
				start := math.Max(0, m.Seconds-1)
				end := start + supercutDefaultClip
				if m.EndSeconds != nil && *m.EndSeconds > m.Seconds {
					end = math.Min(*m.EndSeconds, start+supercutMaxClip)
					end = math.Max(end, start+supercutMinClip*2)
				}
				end = math.Min(end, length)
				if end-start >= supercutMinClip {
					list = append(list, supercutCandidate{start, end, m.Title})
				}
			}
			if len(list) == 0 && !s.IsPart() {
				for _, seg := range reels[s.ID] {
					if seg.End-seg.Start >= supercutMinClip && seg.End <= length {
						list = append(list, supercutCandidate{seg.Start, math.Min(seg.End, seg.Start+supercutMaxClip), ""})
					}
				}
			}
			if len(list) == 0 {
				start := length / 3
				list = append(list, supercutCandidate{start, math.Min(length, start+supercutDefaultClip), ""})
			}
			moments[s.ID] = spreadOut(list, supercutPerScene)
		}

		// the scenes take turns, best first, until it is long enough
		used := 0.0
		for round := 0; round < supercutPerScene && used < budget; round++ {
			for _, s := range scenes {
				list := moments[s.ID]
				if round >= len(list) {
					continue
				}
				c := list[round]
				base := 0.0
				if a, _, ok := s.PartWindow(); ok {
					base = a
				}
				clips = append(clips, SupercutClip{
					SceneID: s.ID, Start: c.start, End: c.end,
					FileStart: base + c.start, FileEnd: base + c.end, Title: c.title,
				})
				used += c.end - c.start
				if used >= budget {
					break
				}
			}
		}
		return nil
	})
	return clips, err
}

// spreadOut keeps at most n moments, spread through the scene.
func spreadOut(list []supercutCandidate, n int) []supercutCandidate {
	if len(list) <= n {
		return list
	}
	ret := make([]supercutCandidate, 0, n)
	for i := 0; i < n; i++ {
		ret = append(ret, list[i*(len(list)-1)/(n-1)])
	}
	// the middle one first: usually the heart of the scene
	if n >= 3 {
		ret[0], ret[1] = ret[1], ret[0]
	}
	return ret
}

// ---------------------------------------------------------------- video

// SupercutVideo is how making a supercut video is going.
type SupercutVideo struct {
	Status   string // "running", "done" or "failed"
	Done     int
	Total    int
	Size     int64
	Name     string
	Error    string
	At       time.Time
	filePath string
}

var supercutVideos sync.Map // key -> *SupercutVideo

// SupercutVideoFor is the latest supercut video for a key, or nil.
func SupercutVideoFor(key string) *SupercutVideo {
	v, ok := supercutVideos.Load(key)
	if !ok {
		return nil
	}
	z := *v.(*SupercutVideo)
	if z.Status == "done" {
		if _, err := os.Stat(z.filePath); err != nil {
			return nil
		}
	}
	return &z
}

// SupercutVideoPath is where a finished supercut video is, and its name.
func SupercutVideoPath(key string) (string, string, bool) {
	z := SupercutVideoFor(key)
	if z == nil || z.Status != "done" {
		return "", "", false
	}
	return z.filePath, z.Name, true
}

type supercutSource struct {
	path  string
	audio bool
	clip  SupercutClip
}

// StartSupercutVideo makes one video of a supercut in the background: each
// moment is converted to 720p so they join smoothly.
func StartSupercutVideo(ctx context.Context, key, name string, clips []SupercutClip) (int, error) {
	if len(clips) == 0 {
		return 0, errors.New("no moments to make a video from")
	}
	if z := SupercutVideoFor(key); z != nil && z.Status == "running" {
		return 0, errors.New("already making this video")
	}
	mgr := GetInstance()
	if mgr.FFMpeg == nil {
		return 0, errors.New("ffmpeg not available")
	}

	// the files, read now with the viewer's access
	var sources []supercutSource
	r := mgr.Repository
	ids := make([]int, len(clips))
	for i, c := range clips {
		ids[i] = c.SceneID
	}
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		found, err := r.Scene.FindMany(ctx, ids)
		if err != nil {
			return err
		}
		byID := map[int]*models.Scene{}
		for _, s := range found {
			if s != nil {
				if err := s.LoadPrimaryFile(ctx, r.File); err != nil {
					return err
				}
				byID[s.ID] = s
			}
		}
		for _, c := range clips {
			s := byID[c.SceneID]
			if s == nil || s.Files.Primary() == nil {
				continue
			}
			vf := s.Files.Primary()
			sources = append(sources, supercutSource{path: vf.Path, audio: vf.AudioCodec != "", clip: c})
		}
		return nil
	}); err != nil {
		return 0, err
	}
	if len(sources) == 0 {
		return 0, errors.New("no moments to make a video from")
	}

	dir := filepath.Join(mgr.Config.GetGeneratedPath(), "supercuts")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, err
	}
	// a day is long enough to download it
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
	safeKey := strings.NewReplacer("|", "-", "/", "-").Replace(key)
	out := filepath.Join(dir, safeKey+".mp4")
	fileName := SafeFileName(name) + " - best of.mp4"

	set := func(z SupercutVideo) {
		z.At = time.Now()
		z.Name = fileName
		z.filePath = out
		supercutVideos.Store(key, &z)
	}
	set(SupercutVideo{Status: "running", Total: len(sources)})

	return mgr.JobManager.Add(ctx, "Making the best of "+name, job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		progress.SetTotal(len(sources) + 1)
		err := makeSupercutVideo(ctx, out, sources, func(done int) {
			progress.SetProcessed(done)
			set(SupercutVideo{Status: "running", Done: done, Total: len(sources)})
		})
		if err != nil {
			_ = os.Remove(out)
			logger.Warnf("[supercut] %s: %v", name, err)
			set(SupercutVideo{Status: "failed", Error: err.Error(), Total: len(sources)})
			return nil
		}
		z := SupercutVideo{Status: "done", Done: len(sources), Total: len(sources)}
		if st, err := os.Stat(out); err == nil {
			z.Size = st.Size()
		}
		set(z)
		logger.Infof("[supercut] made the best of %s: %d moments", name, len(sources))
		return nil
	})), nil
}

func makeSupercutVideo(ctx context.Context, out string, sources []supercutSource, report func(int)) error {
	ff := GetInstance().FFMpeg
	work, err := os.MkdirTemp(filepath.Dir(out), "parts-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	const vf = "scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=30,format=yuv420p"
	var list strings.Builder
	for i, src := range sources {
		if job.IsCancelled(ctx) {
			return errors.New("stopped")
		}
		length := src.clip.FileEnd - src.clip.FileStart
		part := filepath.Join(work, fmt.Sprintf("%04d.mp4", i))
		args := []string{"-hide_banner", "-nostats", "-v", "error", "-y",
			"-ss", strconv.FormatFloat(src.clip.FileStart, 'f', 3, 64),
			"-i", src.path,
		}
		if !src.audio {
			// silence, so every part has sound and they join cleanly
			args = append(args, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo")
		}
		args = append(args, "-t", strconv.FormatFloat(length, 'f', 3, 64), "-map", "0:v:0")
		if src.audio {
			args = append(args, "-map", "0:a:0")
		} else {
			args = append(args, "-map", "1:a:0")
		}
		args = append(args,
			"-vf", vf,
			// a short fade in and out at each join
			"-af", fmt.Sprintf("afade=t=in:d=0.3,afade=t=out:st=%.3f:d=0.4,aresample=48000", math.Max(0, length-0.4)),
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "21",
			"-c:a", "aac", "-b:a", "160k", "-ac", "2",
			"-shortest", "-movflags", "+faststart",
			part,
		)
		cmd := ff.Command(ctx, args)
		if msg, err := cmd.CombinedOutput(); err != nil {
			// one moment that can't be read is left out
			logger.Warnf("[supercut] moment %d of scene %d: %v: %s", i+1, src.clip.SceneID, err, strings.TrimSpace(string(msg)))
			report(i + 1)
			continue
		}
		fmt.Fprintf(&list, "file '%s'\n", filepath.Base(part))
		report(i + 1)
	}
	if list.Len() == 0 {
		return errors.New("none of the moments could be read")
	}
	listPath := filepath.Join(work, "list.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0644); err != nil {
		return err
	}
	tmp := out + ".tmp.mp4"
	cmd := ff.Command(ctx, []string{"-hide_banner", "-nostats", "-v", "error", "-y",
		"-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy", "-movflags", "+faststart", tmp})
	if msg, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("joining: %w: %s", err, strings.TrimSpace(string(msg)))
	}
	return os.Rename(tmp, out)
}
