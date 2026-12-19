package manager

// Stasharr: several scenes inside one file. A long video (a compilation or
// a full movie) is split into parts; each part is a scene of its own that
// shares the file and remembers where in it it starts and ends. Nothing is
// copied or converted.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

// MinPartSeconds is the shortest a part can be.
const MinPartSeconds = 5.0

// maxParts is the most parts one split can make.
const maxParts = 200

// ScenePartSpec is one part to make, in seconds from the start of the scene
// being split.
type ScenePartSpec struct {
	Title string
	Start float64
	End   float64
}

// SplitOptions says what the parts get from the scene they come from.
type SplitOptions struct {
	CopyMetadata bool
	CopyMarkers  bool
}

func checkPart(start, end, length float64) (float64, float64, error) {
	if math.IsNaN(start) || math.IsNaN(end) {
		return 0, 0, errors.New("a part needs a start and an end")
	}
	if start < 0 {
		start = 0
	}
	// allow a little slack at the end for rounded times
	if end > length {
		if end-length > 1 {
			return 0, 0, fmt.Errorf("a part ends at %s, after the video's end (%s)", clock(end), clock(length))
		}
		end = length
	}
	if end-start < MinPartSeconds {
		return 0, 0, fmt.Errorf("the part from %s to %s is too short: parts are at least %d seconds", clock(start), clock(end), int(MinPartSeconds))
	}
	return start, end, nil
}

func clock(sec float64) string {
	s := int(sec + 0.5)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// SplitScene makes a new scene from each part of a scene's file and returns
// their ids. Parts of a part are taken from within it. The new scenes get
// covers, previews and sprites made in the background.
func SplitScene(ctx context.Context, sceneID int, parts []ScenePartSpec, opts SplitOptions) ([]int, error) {
	if len(parts) == 0 {
		return nil, errors.New("add at least one part")
	}
	if len(parts) > maxParts {
		return nil, fmt.Errorf("at most %d parts at a time", maxParts)
	}

	mgr := GetInstance()
	r := mgr.Repository
	var ids []int
	err := r.WithTxn(ctx, func(ctx context.Context) error {
		src, err := r.Scene.Find(ctx, sceneID)
		if err != nil {
			return err
		}
		if src == nil {
			return fmt.Errorf("scene %d not found", sceneID)
		}
		if err := src.LoadPrimaryFile(ctx, r.File); err != nil {
			return err
		}
		vf := src.Files.Primary()
		if vf == nil {
			return errors.New("the scene has no file")
		}
		if vf.IsAudioOnly() {
			return errors.New("audio files cannot be split into parts")
		}

		base, length := 0.0, vf.Duration
		if s, l, ok := src.PartWindow(); ok {
			base, length = s, l
		}
		if length <= 0 {
			return errors.New("the video's length is not known yet: scan it first")
		}

		// check every part before making any
		type window struct{ start, end float64 }
		windows := make([]window, len(parts))
		for i, p := range parts {
			start, end, err := checkPart(p.Start, p.End, length)
			if err != nil {
				return fmt.Errorf("part %d: %w", i+1, err)
			}
			windows[i] = window{start, end}
		}

		if opts.CopyMetadata {
			if err := src.LoadPerformerIDs(ctx, r.Scene); err != nil {
				return err
			}
			if err := src.LoadTagIDs(ctx, r.Scene); err != nil {
				return err
			}
			if err := src.LoadGroups(ctx, r.Scene); err != nil {
				return err
			}
		}

		var markers []*models.SceneMarker
		markerTags := map[int][]int{}
		if opts.CopyMarkers {
			markers, err = r.SceneMarker.FindBySceneID(ctx, src.ID)
			if err != nil {
				return err
			}
			for _, m := range markers {
				if markerTags[m.ID], err = r.SceneMarker.GetTagIDs(ctx, m.ID); err != nil {
					return err
				}
			}
		}

		name := strings.TrimSpace(src.GetTitle())
		for i, p := range parts {
			w := windows[i]
			ns := models.NewScene()
			ns.Title = strings.TrimSpace(p.Title)
			if ns.Title == "" {
				ns.Title = name + " - Part " + strconv.Itoa(i+1)
			}
			if opts.CopyMetadata {
				ns.StudioID = src.StudioID
				ns.Date = src.Date
				ns.ProductionDate = src.ProductionDate
				ns.Director = src.Director
				ns.Code = src.Code
				ns.PerformerIDs = models.NewRelatedIDs(src.PerformerIDs.List())
				ns.TagIDs = models.NewRelatedIDs(src.TagIDs.List())
				// in the same movies, numbered in order
				var groups []models.GroupsScenes
				for _, g := range src.Groups.List() {
					idx := i + 1
					groups = append(groups, models.GroupsScenes{GroupID: g.GroupID, SceneIndex: &idx})
				}
				ns.Groups = models.NewRelatedGroups(groups)
			}
			if err := r.Scene.Create(ctx, &ns, []models.FileID{vf.ID}); err != nil {
				return fmt.Errorf("making part %d: %w", i+1, err)
			}
			start, end := base+w.start, base+w.end
			if err := sqlite.SetScenePart(ctx, ns.ID, &start, &end); err != nil {
				return err
			}

			for _, m := range markers {
				if m.Seconds < w.start || m.Seconds >= w.end {
					continue
				}
				nm := models.SceneMarker{
					Title:        m.Title,
					Seconds:      m.Seconds - w.start,
					PrimaryTagID: m.PrimaryTagID,
					SceneID:      ns.ID,
				}
				if m.EndSeconds != nil {
					e := math.Min(*m.EndSeconds, w.end) - w.start
					nm.EndSeconds = &e
				}
				if err := r.SceneMarker.Create(ctx, &nm); err != nil {
					return err
				}
				if tags := markerTags[m.ID]; len(tags) > 0 {
					if err := r.SceneMarker.UpdateTags(ctx, nm.ID, tags); err != nil {
						return err
					}
				}
			}
			ids = append(ids, ns.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	logger.Infof("[parts] split scene %d into %d part(s)", sceneID, len(ids))
	generatePartMedia(ctx, ids)
	return ids, nil
}

// SetScenePart changes where a part starts and ends, in seconds in its file,
// or with nil makes it the whole file again. Its cover, preview and sprite
// are made again.
func SetScenePart(ctx context.Context, sceneID int, start, end *float64) error {
	r := GetInstance().Repository
	err := r.WithTxn(ctx, func(ctx context.Context) error {
		s, err := r.Scene.Find(ctx, sceneID)
		if err != nil {
			return err
		}
		if s == nil {
			return fmt.Errorf("scene %d not found", sceneID)
		}
		if start == nil && end == nil {
			return sqlite.SetScenePart(ctx, sceneID, nil, nil)
		}
		if start == nil || end == nil {
			return errors.New("a part needs both a start and an end")
		}
		if err := s.LoadPrimaryFile(ctx, r.File); err != nil {
			return err
		}
		vf := s.Files.Primary()
		if vf == nil || vf.Duration <= 0 {
			return errors.New("the scene has no file of known length")
		}
		a, b, err := checkPart(*start, *end, vf.Duration)
		if err != nil {
			return err
		}
		return sqlite.SetScenePart(ctx, sceneID, &a, &b)
	})
	if err != nil {
		return err
	}
	generatePartMedia(ctx, []int{sceneID})
	return nil
}

// generatePartMedia makes covers, previews and sprites for parts, as the
// generate defaults say, in the background.
func generatePartMedia(ctx context.Context, ids []int) {
	mgr := GetInstance()
	sids := make([]string, len(ids))
	for i, id := range ids {
		sids[i] = strconv.Itoa(id)
	}
	gen := GenerateMetadataInput{
		Covers:    true,
		Previews:  true,
		Sprites:   true,
		SceneIDs:  sids,
		Overwrite: true,
	}
	if def := mgr.Config.GetDefaultGenerateSettings(); def != nil {
		gen.Previews = def.Previews
		gen.ImagePreviews = def.ImagePreviews
		gen.Sprites = def.Sprites
		gen.Markers = def.Markers
		gen.MarkerImagePreviews = def.MarkerImagePreviews
		gen.MarkerScreenshots = def.MarkerScreenshots
	}
	if _, err := mgr.Generate(context.WithoutCancel(ctx), gen); err != nil {
		logger.Errorf("[parts] generate: %v", err)
	}
}
