package manager

// Stasharr: find where one scene ends and the next begins in a long video
// (a compilation or a full movie), to fill in the Parts tab. Nothing is
// made from them until someone checks them and makes the parts.
//
// It looks at two things, both quick to read from a file:
//   - the picture: a tiny copy of every key frame, so each stretch of the
//     video has a colour signature (room, lighting, skin, clothes). Camera
//     cuts inside a scene keep it roughly the same; a new scene changes it.
//   - breaks: black frames and silence, which compilations and movies
//     usually put between scenes.
// A point where the colours before and after differ a lot, and better
// still where there is a break, is a likely start of a new scene.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
)

// PartSuggestion is a scene found in a long video, in seconds of the scene
// that was looked at.
type PartSuggestion struct {
	Start float64
	End   float64
	// Sure when the break between it and the one before is clear (a black
	// screen or silence as well as a change of picture)
	Sure bool
}

// PartFinding is how looking for the scenes in a video is going.
type PartFinding struct {
	Status   string // "running", "done" or "failed"
	Progress float64
	Parts    []PartSuggestion
	Error    string
	At       time.Time
}

var partFindings sync.Map // scene id -> *PartFinding

// PartFindingFor is the latest look for the scenes in a video, or nil.
func PartFindingFor(sceneID int) *PartFinding {
	if v, ok := partFindings.Load(sceneID); ok {
		f := *v.(*PartFinding)
		return &f
	}
	return nil
}

const (
	// thumbnail size for the colour signature
	findW, findH = 16, 9
	// how much picture on each side of a point is compared
	findWindow = 40.0
	// scenes are at least this long
	findMinScene = 90.0
)

// StartFindParts looks for the scenes in a scene's video in the background.
func StartFindParts(ctx context.Context, sceneID int) (int, error) {
	mgr := GetInstance()
	var vf *models.VideoFile
	var title string
	var base, length float64
	if err := mgr.Repository.WithReadTxn(ctx, func(ctx context.Context) error {
		s, err := mgr.Repository.Scene.Find(ctx, sceneID)
		if err != nil {
			return err
		}
		if s == nil {
			return fmt.Errorf("scene %d not found", sceneID)
		}
		if err := s.LoadPrimaryFile(ctx, mgr.Repository.File); err != nil {
			return err
		}
		vf = s.Files.Primary()
		title = s.GetTitle()
		if vf != nil {
			base, length = 0, vf.Duration
			if a, l, ok := s.PartWindow(); ok {
				base, length = a, l
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	if vf == nil || vf.IsAudioOnly() {
		return 0, errors.New("the scene has no video file")
	}
	if length < 2*findMinScene {
		return 0, fmt.Errorf("the video is too short to hold several scenes")
	}
	if cur := PartFindingFor(sceneID); cur != nil && cur.Status == "running" {
		return 0, errors.New("already looking for the scenes in this video")
	}

	state := &PartFinding{Status: "running", At: time.Now()}
	partFindings.Store(sceneID, state)
	set := func(f PartFinding) {
		f.At = time.Now()
		partFindings.Store(sceneID, &f)
	}

	return mgr.JobManager.Add(ctx, "Finding the scenes in "+title, job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		parts, err := findParts(ctx, vf.Path, vf.AudioCodec != "", base, length, func(p float64) {
			progress.SetPercent(p)
			set(PartFinding{Status: "running", Progress: p})
		})
		if err != nil {
			logger.Warnf("[parts] finding scenes in %q: %v", title, err)
			set(PartFinding{Status: "failed", Error: err.Error()})
			return nil
		}
		logger.Infof("[parts] found %d scene(s) in %q", len(parts), title)
		set(PartFinding{Status: "done", Progress: 1, Parts: parts})
		return nil
	})), nil
}

type findFrame struct {
	t    float64
	hist [27]float64
	luma float64
	// a flat, almost black picture: a break, not a dark scene
	black bool
}

var (
	showinfoRe     = regexp.MustCompile(`Parsed_showinfo.*\bpts_time:\s*([0-9.]+)`)
	silenceStartRe = regexp.MustCompile(`silence_start:\s*([0-9.]+)`)
	silenceEndRe   = regexp.MustCompile(`silence_end:\s*([0-9.]+)`)
)

// findParts reads the video between base and base+length (seconds in the
// file) and returns the scenes in it, in seconds from base.
func findParts(ctx context.Context, path string, audio bool, base, length float64, progress func(float64)) ([]PartSuggestion, error) {
	ff := GetInstance().FFMpeg
	if ff == nil {
		return nil, errors.New("ffmpeg not available")
	}
	window := []string{}
	if base > 0 {
		window = append(window, "-ss", strconv.FormatFloat(base, 'f', 3, 64))
	}
	limit := []string{"-t", strconv.FormatFloat(length, 'f', 3, 64)}

	progress(0.05)
	// key frames only, tiny: fast even for hours of video
	args := append([]string{"-hide_banner", "-nostats", "-v", "info", "-skip_frame", "nokey"}, window...)
	args = append(args, "-i", path)
	args = append(args, limit...)
	args = append(args, "-an", "-sn", "-dn",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=area,showinfo", findW, findH),
		"-fps_mode", "passthrough", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
	cmd := ff.Command(ctx, args)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("reading the picture: %w: %s", err, lastLines(stderr.String(), 3))
	}
	frames := readFindFrames(stdout.Bytes(), stderr.String())
	if len(frames) < 10 {
		return nil, errors.New("could not read enough of the picture")
	}
	progress(0.6)

	var silences [][2]float64
	if audio {
		args := append([]string{"-hide_banner", "-nostats", "-v", "info"}, window...)
		args = append(args, "-i", path)
		args = append(args, limit...)
		args = append(args, "-vn", "-sn", "-dn", "-af", "silencedetect=noise=-42dB:d=0.8", "-f", "null", "-")
		cmd := ff.Command(ctx, args)
		var errb bytes.Buffer
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			logger.Debugf("[parts] silence: %v", err)
		} else {
			silences = readSilences(errb.String(), length)
		}
	}
	progress(0.9)

	return pickParts(frames, silences, length), nil
}

func readFindFrames(raw []byte, info string) []findFrame {
	var times []float64
	sc := bufio.NewScanner(strings.NewReader(info))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		if m := showinfoRe.FindStringSubmatch(sc.Text()); m != nil {
			t, _ := strconv.ParseFloat(m[1], 64)
			times = append(times, t)
		}
	}
	size := findW * findH * 3
	n := min(len(raw)/size, len(times))
	frames := make([]findFrame, 0, n)
	for i := 0; i < n; i++ {
		px := raw[i*size : (i+1)*size]
		f := findFrame{t: times[i]}
		for p := 0; p < findW*findH; p++ {
			r, g, b := px[p*3], px[p*3+1], px[p*3+2]
			// 3 levels of each colour: 27 bins
			bin := int(r)*3/256*9 + int(g)*3/256*3 + int(b)*3/256
			f.hist[bin]++
			f.luma += 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
		}
		pixels := float64(findW * findH)
		for k := range f.hist {
			f.hist[k] /= pixels
		}
		f.luma /= pixels * 255
		bright := 0
		for p := 0; p < findW*findH; p++ {
			if int(px[p*3])+int(px[p*3+1])+int(px[p*3+2]) > 3*40 {
				bright++
			}
		}
		f.black = f.luma < blackLuma && bright <= findW*findH/50
		frames = append(frames, f)
	}
	sort.Slice(frames, func(a, b int) bool { return frames[a].t < frames[b].t })
	return frames
}

func readSilences(info string, length float64) [][2]float64 {
	var ret [][2]float64
	start := -1.0
	sc := bufio.NewScanner(strings.NewReader(info))
	for sc.Scan() {
		line := sc.Text()
		if m := silenceStartRe.FindStringSubmatch(line); m != nil {
			start, _ = strconv.ParseFloat(m[1], 64)
		} else if m := silenceEndRe.FindStringSubmatch(line); m != nil && start >= 0 {
			end, _ := strconv.ParseFloat(m[1], 64)
			ret = append(ret, [2]float64{start, end})
			start = -1
		}
	}
	if start >= 0 {
		ret = append(ret, [2]float64{start, length})
	}
	return ret
}

const blackLuma = 0.07

// pickParts scores every key frame as a possible start of a new scene and
// keeps the best ones, at least findMinScene apart.
func pickParts(frames []findFrame, silences [][2]float64, length float64) []PartSuggestion {
	type candidate struct {
		t, score     float64
		gapA, gapB   float64 // the break: the scene before ends at gapA, the next starts at gapB
		black, quiet bool
	}

	// runs of black frames
	type run struct{ a, b float64 }
	var blacks []run
	for i := 0; i < len(frames); i++ {
		if !frames[i].black {
			continue
		}
		j := i
		for j+1 < len(frames) && frames[j+1].black {
			j++
		}
		end := length
		if j+1 < len(frames) {
			end = frames[j+1].t
		}
		blacks = append(blacks, run{frames[i].t, end})
		i = j
	}

	// colour signature of the picture between two times, black left out
	signature := func(a, b float64) ([27]float64, int) {
		var h [27]float64
		n := 0
		lo := sort.Search(len(frames), func(i int) bool { return frames[i].t >= a })
		for i := lo; i < len(frames) && frames[i].t < b; i++ {
			if frames[i].black {
				continue
			}
			for k := range h {
				h[k] += frames[i].hist[k]
			}
			n++
		}
		if n > 0 {
			for k := range h {
				h[k] /= float64(n)
			}
		}
		return h, n
	}
	distance := func(x, y [27]float64) float64 {
		d := 0.0
		for k := range x {
			d += math.Abs(x[k] - y[k])
		}
		return d / 2 // 0 same, 1 nothing in common
	}

	var cands []candidate
	for i := 1; i < len(frames); i++ {
		t := frames[i].t
		if t < findMinScene/2 || t > length-findMinScene/2 {
			continue
		}
		c := candidate{t: t, gapA: t, gapB: t}
		// a black screen right here: compare around it, and split inside it
		for _, b := range blacks {
			if b.a <= t+2 && b.b >= t-2 {
				c.black = true
				c.gapA, c.gapB = b.a, b.b
				break
			}
		}
		for _, s := range silences {
			if s[0] <= c.gapB+3 && s[1] >= c.gapA-3 {
				c.quiet = true
				if !c.black {
					c.gapA, c.gapB = s[0], s[1]
					// the new scene starts at the first frame after the silence
				}
				break
			}
		}
		before, nb := signature(c.gapA-findWindow, c.gapA)
		after, na := signature(c.gapB, c.gapB+findWindow)
		if nb < 3 || na < 3 {
			continue
		}
		c.score = distance(before, after)
		cands = append(cands, c)
	}
	if len(cands) == 0 {
		return []PartSuggestion{{Start: 0, End: length}}
	}

	// how different the picture usually is across a camera cut in this
	// video (the median, and the median distance from it): a new scene has
	// to stand out from that
	scores := make([]float64, len(cands))
	for i, c := range cands {
		scores[i] = c.score
	}
	sort.Float64s(scores)
	typical := scores[len(scores)/2]
	dev := make([]float64, len(scores))
	for i, v := range scores {
		dev[i] = math.Abs(v - typical)
	}
	sort.Float64s(dev)
	spread := math.Max(dev[len(dev)/2]*1.4826, 0.04)

	for i := range cands {
		c := &cands[i]
		z := (c.score - typical) / spread
		if c.black {
			z += 1.5
		}
		if c.quiet {
			z += 1.0
		}
		c.score = z
	}

	// a new scene is the strongest change around it
	peak := make([]bool, len(cands))
	for i, c := range cands {
		peak[i] = true
		for j, o := range cands {
			if j != i && math.Abs(o.t-c.t) <= findMinScene/2 && (o.score > c.score || (o.score == c.score && j < i)) {
				peak[i] = false
				break
			}
		}
	}

	order := make([]int, len(cands))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return cands[order[a]].score > cands[order[b]].score })

	var picked []candidate
	for _, i := range order {
		c := cands[i]
		if c.score < 1.7 {
			break
		}
		if !peak[i] {
			continue
		}
		near := false
		for _, p := range picked {
			if math.Abs(p.t-c.t) < findMinScene {
				near = true
				break
			}
		}
		if !near {
			picked = append(picked, c)
		}
		if len(picked) >= 80 {
			break
		}
	}
	sort.Slice(picked, func(a, b int) bool { return picked[a].t < picked[b].t })

	// the change is spread over a few key frames: put a break with no black
	// screen or silence at the sharpest change close by
	const short = 16.0
	for i := range picked {
		p := &picked[i]
		if p.black || p.quiet {
			continue
		}
		best, bestT := -1.0, p.t
		for _, f := range frames {
			if f.t < p.t-findWindow/2 || f.t > p.t+findWindow/2 || f.black {
				continue
			}
			before, nb := signature(f.t-short, f.t)
			after, na := signature(f.t, f.t+short)
			if nb == 0 || na == 0 {
				continue
			}
			if d := distance(before, after); d > best {
				best, bestT = d, f.t
			}
		}
		p.t, p.gapA, p.gapB = bestT, bestT, bestT
	}

	var ret []PartSuggestion
	start, sure := 0.0, true
	for _, p := range picked {
		end := math.Max(p.gapA, start+MinPartSeconds)
		ret = append(ret, PartSuggestion{Start: start, End: end, Sure: sure})
		start = p.gapB
		sure = (p.black || p.quiet) && p.score >= 3.5
	}
	if length-start >= MinPartSeconds {
		ret = append(ret, PartSuggestion{Start: start, End: length, Sure: sure})
	}
	// round to whole seconds, as they are shown
	for i := range ret {
		ret[i].Start = math.Round(ret[i].Start)
		ret[i].End = math.Round(ret[i].End)
	}
	return ret
}
