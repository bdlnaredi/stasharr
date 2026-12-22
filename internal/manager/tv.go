package manager

// Stasharr: TV channels. Each channel is an endless programme of scenes, or
// of marker moments, picked by tags, performers, studios and movies. Like
// TV, it is on whether anyone watches: the order is shuffled once a day,
// and tuning in starts wherever the channel is now. Everyone sees only
// what their tier lets them see.

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"strconv"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

// Channels that are always there, with ids below zero.
const (
	TVEverything  = -1
	TVMoments     = -2
	TVNew         = -3
	TVFavourites  = -4
	tvMaxScenes   = 600
	tvMaxMoments  = 1500
	tvCacheFor    = 15 * time.Minute
	tvMinScene    = 30.0
	tvMomentLead  = 2.0
	tvDefaultClip = 45
)

// TVChannelInfo is a channel to show: one of the built-in ones, or one an
// admin made.
type TVChannelInfo struct {
	sqlite.TVChannel
	BuiltIn bool
}

// BuiltInTVChannels are the channels that are always there.
func BuiltInTVChannels() []TVChannelInfo {
	return []TVChannelInfo{
		{TVChannel: sqlite.TVChannel{ID: TVEverything, Name: "Everything", Kind: "scenes"}, BuiltIn: true},
		{TVChannel: sqlite.TVChannel{ID: TVMoments, Name: "Best moments", Kind: "moments", ClipSeconds: tvDefaultClip}, BuiltIn: true},
		{TVChannel: sqlite.TVChannel{ID: TVNew, Name: "New this month", Kind: "scenes"}, BuiltIn: true},
		{TVChannel: sqlite.TVChannel{ID: TVFavourites, Name: "My favourites", Kind: "scenes"}, BuiltIn: true},
	}
}

// TVChannelFor finds a channel by id, built-in or not.
func TVChannelFor(ctx context.Context, id int) (*TVChannelInfo, error) {
	if id < 0 {
		for _, c := range BuiltInTVChannels() {
			if c.ID == id {
				c := c
				return &c, nil
			}
		}
		return nil, nil
	}
	var ch *sqlite.TVChannel
	r := GetInstance().Repository
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		ch, err = sqlite.TVChannelByID(ctx, id)
		return err
	}); err != nil || ch == nil {
		return nil, err
	}
	return &TVChannelInfo{TVChannel: *ch}, nil
}

// TVProgramme is one thing a channel shows: a scene, or a moment of one.
// Start and End are in the scene's own time; FileStart and FileEnd in its
// file (they differ for a part of a longer file).
type TVProgramme struct {
	SceneID   int
	Start     float64
	End       float64
	FileStart float64
	FileEnd   float64
	Title     string
}

func (p TVProgramme) length() float64 { return p.End - p.Start }

type tvSchedule struct {
	items []TVProgramme
	cycle float64
	day   int64
	at    time.Time
}

var (
	tvMu    sync.Mutex
	tvCache = map[string]*tvSchedule{}
)

// ForgetTVSchedules drops the worked-out schedules, after a channel changed.
func ForgetTVSchedules() {
	tvMu.Lock()
	tvCache = map[string]*tvSchedule{}
	tvMu.Unlock()
}

func tvSeed(channel int, day int64) int64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%d/%d", channel, day)
	return int64(h.Sum64() >> 1)
}

func tvIDs(list []int) []string {
	ret := make([]string, len(list))
	for i, v := range list {
		ret[i] = strconv.Itoa(v)
	}
	return ret
}

// tvSceneFilter is the scenes a channel picks from, or nil for all of them.
func tvSceneFilter(ctx context.Context, ch TVChannelInfo) (*models.SceneFilterType, bool, error) {
	f := &models.SceneFilterType{}
	set := false
	all := -1
	if len(ch.TagIDs) > 0 {
		f.Tags = &models.HierarchicalMultiCriterionInput{Value: tvIDs(ch.TagIDs), Modifier: models.CriterionModifierIncludes, Depth: &all}
		set = true
	}
	if len(ch.PerformerIDs) > 0 {
		f.Performers = &models.MultiCriterionInput{Value: tvIDs(ch.PerformerIDs), Modifier: models.CriterionModifierIncludes}
		set = true
	}
	if len(ch.StudioIDs) > 0 {
		f.Studios = &models.HierarchicalMultiCriterionInput{Value: tvIDs(ch.StudioIDs), Modifier: models.CriterionModifierIncludes, Depth: &all}
		set = true
	}
	if len(ch.GroupIDs) > 0 {
		f.Groups = &models.HierarchicalMultiCriterionInput{Value: tvIDs(ch.GroupIDs), Modifier: models.CriterionModifierIncludes, Depth: &all}
		set = true
	}
	switch ch.ID {
	case TVNew:
		f.CreatedAt = &models.TimestampCriterionInput{
			Value:    time.Now().AddDate(0, 0, -30).Format(time.RFC3339),
			Modifier: models.CriterionModifierGreaterThan,
		}
		set = true
	case TVFavourites:
		fav, err := sqlite.SiteFavoriteModelIDs(ctx, sqlite.PlaylistUserID(ctx))
		if err != nil {
			return nil, false, err
		}
		if len(fav) == 0 {
			return nil, true, nil // nothing to show
		}
		f.Performers = &models.MultiCriterionInput{Value: tvIDs(fav), Modifier: models.CriterionModifierIncludes}
		set = true
	}
	if !set {
		return nil, false, nil
	}
	return f, false, nil
}

// buildTVSchedule works out what a channel shows today, for this viewer.
func buildTVSchedule(ctx context.Context, ch TVChannelInfo, day int64) (*tvSchedule, error) {
	r := GetInstance().Repository
	seed := tvSeed(ch.ID, day)
	order := "random_" + strconv.FormatInt(seed%1e8, 10)
	var items []TVProgramme

	err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		// scenes, with their file's length; FindMany leaves out what the
		// viewer's tier hides
		loadScenes := func(sceneIDs []int) (map[int]*models.Scene, error) {
			found, err := r.Scene.FindMany(ctx, sceneIDs)
			if err != nil {
				return nil, err
			}
			ret := map[int]*models.Scene{}
			for _, s := range found {
				if s == nil {
					continue
				}
				if err := s.LoadPrimaryFile(ctx, r.File); err != nil {
					return nil, err
				}
				vf := s.Files.Primary()
				if vf == nil || vf.IsAudioOnly() || vf.Duration <= 0 {
					continue
				}
				ret[s.ID] = s
			}
			return ret, nil
		}
		window := func(s *models.Scene) (base, length float64) {
			if a, l, ok := s.PartWindow(); ok {
				return a, l
			}
			return 0, s.Files.Primary().Duration
		}

		if ch.Kind == "moments" {
			mf := &models.SceneMarkerFilterType{}
			all := -1
			if len(ch.TagIDs) > 0 {
				// moments marked with the tags, or in scenes that have them
				mf.Tags = &models.HierarchicalMultiCriterionInput{Value: tvIDs(ch.TagIDs), Modifier: models.CriterionModifierIncludes, Depth: &all}
			}
			if len(ch.PerformerIDs) > 0 {
				mf.Performers = &models.MultiCriterionInput{Value: tvIDs(ch.PerformerIDs), Modifier: models.CriterionModifierIncludes}
			}
			sf, none, err := tvSceneFilter(ctx, TVChannelInfo{TVChannel: sqlite.TVChannel{ID: ch.ID, StudioIDs: ch.StudioIDs, GroupIDs: ch.GroupIDs}})
			if err != nil || none {
				return err
			}
			mf.SceneFilter = sf
			per := tvMaxMoments
			markers, _, err := r.SceneMarker.Query(ctx, mf, &models.FindFilterType{PerPage: &per, Sort: &order})
			if err != nil {
				return err
			}
			sceneIDs := make([]int, 0, len(markers))
			seen := map[int]bool{}
			for _, m := range markers {
				if !seen[m.SceneID] {
					seen[m.SceneID] = true
					sceneIDs = append(sceneIDs, m.SceneID)
				}
			}
			scenes, err := loadScenes(sceneIDs)
			if err != nil {
				return err
			}
			clip := float64(ch.ClipSeconds)
			if clip < 10 {
				clip = tvDefaultClip
			}
			for _, m := range markers {
				s := scenes[m.SceneID]
				if s == nil {
					continue
				}
				base, length := window(s)
				start := math.Max(0, m.Seconds-tvMomentLead)
				end := start + clip
				if m.EndSeconds != nil && *m.EndSeconds > m.Seconds {
					end = math.Min(*m.EndSeconds, start+clip*2)
					end = math.Max(end, start+10)
				}
				end = math.Min(end, length)
				if end-start < 5 {
					continue
				}
				items = append(items, TVProgramme{
					SceneID: s.ID, Start: start, End: end,
					FileStart: base + start, FileEnd: base + end,
					Title: m.Title,
				})
			}
			return nil
		}

		sf, none, err := tvSceneFilter(ctx, ch)
		if err != nil || none {
			return err
		}
		per := tvMaxScenes
		res, err := r.Scene.Query(ctx, models.SceneQueryOptions{
			QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: &per, Sort: &order}},
			SceneFilter:  sf,
		})
		if err != nil {
			return err
		}
		scenes, err := loadScenes(res.IDs)
		if err != nil {
			return err
		}
		for _, id := range res.IDs {
			s := scenes[id]
			if s == nil {
				continue
			}
			base, length := window(s)
			if length < tvMinScene {
				continue
			}
			items = append(items, TVProgramme{SceneID: id, Start: 0, End: length, FileStart: base, FileEnd: base + length})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// the day's order; the same for everyone who can see the same things
	rnd := rand.New(rand.NewSource(seed))
	rnd.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	// a moment channel: not two of the same scene in a row, where possible
	if ch.Kind == "moments" {
		for i := 1; i < len(items); i++ {
			if items[i].SceneID != items[i-1].SceneID {
				continue
			}
			for j := i + 1; j < len(items); j++ {
				if items[j].SceneID != items[i-1].SceneID {
					items[i], items[j] = items[j], items[i]
					break
				}
			}
		}
	}

	s := &tvSchedule{items: items, day: day, at: time.Now()}
	for _, it := range items {
		s.cycle += it.length()
	}
	return s, nil
}

func tvScheduleFor(ctx context.Context, ch TVChannelInfo, now time.Time) (*tvSchedule, error) {
	day := now.Unix() / 86400
	key := fmt.Sprintf("%d|%d|%d", ch.ID, sqlite.PlaylistUserID(ctx), day)
	tvMu.Lock()
	s := tvCache[key]
	tvMu.Unlock()
	if s != nil && time.Since(s.at) < tvCacheFor {
		return s, nil
	}
	s, err := buildTVSchedule(ctx, ch, day)
	if err != nil {
		return nil, err
	}
	tvMu.Lock()
	if len(tvCache) > 500 {
		tvCache = map[string]*tvSchedule{}
	}
	tvCache[key] = s
	tvMu.Unlock()
	return s, nil
}

// ErrTVEmpty is returned for a channel with nothing the viewer can watch.
var ErrTVEmpty = errors.New("nothing to show on this channel")

// TVNow is what a channel shows now: the programme, how far into it it is,
// and what comes after.
func TVNow(ctx context.Context, ch TVChannelInfo, upNext int) (TVProgramme, float64, []TVProgramme, error) {
	now := time.Now()
	s, err := tvScheduleFor(ctx, ch, now)
	if err != nil {
		return TVProgramme{}, 0, nil, err
	}
	if len(s.items) == 0 || s.cycle <= 0 {
		return TVProgramme{}, 0, nil, ErrTVEmpty
	}
	// how far into today's loop the channel is
	pos := math.Mod(float64(now.Unix()-s.day*86400)+float64(now.Nanosecond())/1e9, s.cycle)
	i := 0
	for ; i < len(s.items); i++ {
		if pos < s.items[i].length() {
			break
		}
		pos -= s.items[i].length()
	}
	if i >= len(s.items) {
		i, pos = 0, 0
	}
	var next []TVProgramme
	for k := 1; k <= upNext && k < len(s.items); k++ {
		next = append(next, s.items[(i+k)%len(s.items)])
	}
	return s.items[i], pos, next, nil
}
