package manager

// Stasharr: keeps the library's metadata filled in from ThePornDB and
// StashDB, ThePornDB first.
//
// Everything only fills what is missing: a value you set is never
// replaced, and lists (aliases, links, performers, tags) only gain entries.
// Each run takes a batch of every kind, oldest synced first, and looks at an
// item again a month later, as both databases keep adding details.
//
//  1. scenes: identify again with each database on its own (identify stops
//     at the first database that matches, so StashDB never filled what
//     ThePornDB left empty)
//  2. performers and studios: linked to a database only when that
//     database lists them in one of your matched scenes
//  3. performers, studios and tags linked to a database: missing details,
//     images, aliases and links filled in; tags linked by exact name
//  4. markers: ThePornDB's markers brought into scenes matched there
//  5. movies: ThePornDB movies' missing cover and details (monthly, with
//     their scene listings)
//  6. duplicates: two performers, studios or tags linked to the same
//     database entry are listed for review (never merged on their own)

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/stashapp/stash/internal/identify"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scraper"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/stashbox"
)

// an item is synced again after this long
const metadataResyncAfter = 30 * 24 * time.Hour

// how many of each kind one run takes
const (
	syncSceneBatch     = 200
	syncPerformerBatch = 200
	syncStudioBatch    = 100
	syncTagBatch       = 300
	syncMarkerBatch    = 200
	syncLinkBatch      = 200
)

// syncBoxes are the configured databases, ThePornDB first, then StashDB,
// then any other.
func syncBoxes(boxes []*models.StashBox) []*models.StashBox {
	ret := append([]*models.StashBox{}, boxes...)
	rank := func(b *models.StashBox) int {
		e := strings.ToLower(b.Endpoint + " " + b.Name)
		switch {
		case strings.Contains(e, "theporndb") || strings.Contains(e, "tpdb"):
			return 0
		case strings.Contains(e, "stashdb"):
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(ret, func(i, j int) bool { return rank(ret[i]) < rank(ret[j]) })
	return ret
}

func boxLabel(b *models.StashBox) string {
	if b.Name != "" {
		return b.Name
	}
	return urlHost(b.Endpoint)
}

func sameEndpoint(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, "/"), strings.TrimRight(b, "/"))
}

func stashIDFor(ids []models.StashID, endpoint string) string {
	for _, id := range ids {
		if sameEndpoint(id.Endpoint, endpoint) {
			return id.StashID
		}
	}
	return ""
}

// StartMetadataSync runs the metadata sync as a job. With all, every item
// is looked at again (in batches), not only the ones due.
func (s *Manager) StartMetadataSync(ctx context.Context, all bool) int {
	return s.JobManager.Add(ctx, "Filling in metadata from ThePornDB and StashDB", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		return runMetadataSync(ctx, progress, all)
	}))
}

func runMetadataSync(ctx context.Context, progress *job.Progress, all bool) error {
	mgr := GetInstance()
	boxes := syncBoxes(mgr.Config.GetStashBoxes())
	if len(boxes) == 0 {
		return errors.New("add ThePornDB and/or StashDB (with their API keys) under Settings > Metadata Providers")
	}
	before := time.Now().Add(-metadataResyncAfter)
	if all {
		before = time.Now()
	}
	steps := []struct {
		name string
		run  func(context.Context, []*models.StashBox, time.Time, *job.Progress) error
	}{
		{"scenes", syncScenes},
		{"links from scenes", linkFromScenes},
		{"performers", syncPerformers},
		{"studios", syncStudios},
		{"tags", syncTags},
		{"markers", syncMarkers},
		{"duplicates", findDuplicates},
	}
	for i, st := range steps {
		if job.IsCancelled(ctx) {
			return nil
		}
		// (identify, run by the scenes step, sets its own count)
		progress.SetTotal(len(steps))
		progress.SetProcessed(i)
		progress.ExecuteTask("Metadata: "+st.name, func() {
			if err := st.run(ctx, boxes, before, progress); err != nil {
				logger.Warnf("[metadata] %s: %v", st.name, err)
			}
		})
	}
	progress.SetTotal(len(steps))
	progress.SetProcessed(len(steps))
	return nil
}

// ---------------------------------------------------------------- 1. scenes

func syncScenes(ctx context.Context, boxes []*models.StashBox, before time.Time, progress *job.Progress) error {
	mgr := GetInstance()
	r := mgr.Repository
	var ids []int
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		ids, err = sqlite.MetadataDue(ctx, "scene", before, syncSceneBatch, "x.organized = 0 AND x.part_start IS NULL")
		return err
	}); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = strconv.Itoa(id)
	}
	no := false
	yes := true
	create := mgr.Config.GetWatcherCreateMissing()
	for _, b := range boxes {
		if job.IsCancelled(ctx) {
			return nil
		}
		endpoint := b.Endpoint
		// every field MERGE: set only when empty, lists only gain entries
		fields := []*identify.FieldOptions{}
		for _, f := range []string{"title", "code", "date", "production_date", "details", "director", "url", "stash_ids"} {
			fields = append(fields, &identify.FieldOptions{Field: f, Strategy: identify.FieldStrategyMerge})
		}
		for _, f := range []string{"studio", "performers", "tags"} {
			c := create
			fields = append(fields, &identify.FieldOptions{Field: f, Strategy: identify.FieldStrategyMerge, CreateMissing: &c})
		}
		opts := identify.Options{
			Sources: []*identify.Source{{Source: &scraper.Source{StashBoxEndpoint: &endpoint}}},
			Options: &identify.MetadataOptions{
				FieldOptions:             fields,
				SetCoverImage:            &no,
				SetOrganized:             &no,
				SkipMultipleMatches:      &yes,
				SkipSingleNamePerformers: &no,
			},
			SceneIDs: strIDs,
		}
		logger.Infof("[metadata] filling in %d scene(s) from %s", len(ids), boxLabel(b))
		if err := CreateIdentifyJob(opts).Execute(ctx, progress); err != nil {
			logger.Warnf("[metadata] scenes from %s: %v", boxLabel(b), err)
		}
	}
	if job.IsCancelled(ctx) {
		// stopped part way: these get another go next time
		return nil
	}
	return r.WithTxn(ctx, func(ctx context.Context) error {
		return sqlite.MarkMetadataSynced(ctx, "scene", ids)
	})
}

// ---------------------------------------------------------------- 2. links from scenes

// linkFromScenes links performers and studios to a database when that
// database lists them in one of the scenes matched there: a name match
// alone is not enough, as many performers share a name.
func linkFromScenes(ctx context.Context, boxes []*models.StashBox, before time.Time, _ *job.Progress) error {
	mgr := GetInstance()
	r := mgr.Repository
	for _, b := range boxes {
		if job.IsCancelled(ctx) {
			return nil
		}
		kind := "scene-link-" + boxKey(b)
		endpoint := strings.TrimRight(strings.ToLower(b.Endpoint), "/")
		var ids []int
		if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
			var err error
			// scenes matched on this database with a performer or studio
			// that is not linked to it
			ids, err = sqlite.MetadataDue(ctx, kind, before, syncLinkBatch, `
EXISTS (SELECT 1 FROM scene_stash_ids si WHERE si.scene_id = x.id AND rtrim(lower(si.endpoint), '/') = ?)
AND (
  EXISTS (SELECT 1 FROM performers_scenes ps WHERE ps.scene_id = x.id AND NOT EXISTS (
    SELECT 1 FROM performer_stash_ids p WHERE p.performer_id = ps.performer_id AND rtrim(lower(p.endpoint), '/') = ?))
  OR (x.studio_id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM studio_stash_ids s WHERE s.studio_id = x.studio_id AND rtrim(lower(s.endpoint), '/') = ?))
)`, endpoint, endpoint, endpoint)
			return err
		}); err != nil {
			return err
		}
		if len(ids) == 0 {
			continue
		}
		client := stashbox.NewClient(*b, stashbox.ExcludeTagPatterns(mgr.Config.GetScraperExcludeTagPatterns()))
		linkedP, linkedS := 0, 0
		for i, id := range ids {
			if job.IsCancelled(ctx) {
				ids = ids[:i]
				break
			}
			if i > 0 {
				time.Sleep(500 * time.Millisecond)
			}
			p, s, err := linkSceneParticipants(ctx, client, b, id)
			if err != nil {
				logger.Debugf("[metadata] links from scene %d on %s: %v", id, boxLabel(b), err)
			}
			linkedP += p
			linkedS += s
		}
		_ = r.WithTxn(ctx, func(ctx context.Context) error { return sqlite.MarkMetadataSynced(ctx, kind, ids) })
		if linkedP+linkedS > 0 {
			logger.Infof("[metadata] linked %d performer(s) and %d studio(s) to %s from their scenes", linkedP, linkedS, boxLabel(b))
		}
	}
	return nil
}

func boxKey(b *models.StashBox) string {
	return strings.NewReplacer("https://", "", "http://", "", "/", "_").Replace(strings.ToLower(strings.TrimRight(b.Endpoint, "/")))
}

// namesOf is a name and its aliases, normalised.
func namesOf(name string, aliases []string) map[string]bool {
	ret := map[string]bool{}
	if k := normalName(name); k != "" {
		ret[k] = true
	}
	for _, a := range aliases {
		if k := normalName(a); k != "" {
			ret[k] = true
		}
	}
	return ret
}

func overlaps(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

func linkSceneParticipants(ctx context.Context, client *stashbox.Client, b *models.StashBox, sceneID int) (int, int, error) {
	mgr := GetInstance()
	r := mgr.Repository

	// the scene as this database has it, found by its files
	var sceneStashID string
	var fps []models.Fingerprints
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		s, err := r.Scene.Find(ctx, sceneID)
		if err != nil || s == nil {
			return err
		}
		if err := s.LoadStashIDs(ctx, r.Scene); err != nil {
			return err
		}
		sceneStashID = stashIDFor(s.StashIDs.List(), b.Endpoint)
		fps, err = mgr.SceneService.GetScenesFingerprints(ctx, []int{sceneID})
		return err
	}); err != nil {
		return 0, 0, err
	}
	if sceneStashID == "" || len(fps) == 0 {
		return 0, 0, nil
	}
	results, err := client.FindSceneByFingerprints(ctx, fps[0])
	if err != nil {
		return 0, 0, err
	}
	var remote *models.ScrapedScene
	for _, res := range results {
		if res != nil && res.RemoteSiteID != nil && strings.EqualFold(*res.RemoteSiteID, sceneStashID) {
			remote = res
		}
	}
	if remote == nil {
		return 0, 0, nil
	}

	linkedP, linkedS := 0, 0
	err = r.WithTxn(ctx, func(ctx context.Context) error {
		// performers
		local, err := r.Performer.FindBySceneID(ctx, sceneID)
		if err != nil {
			return err
		}
		for _, p := range local {
			if err := p.LoadStashIDs(ctx, r.Performer); err != nil {
				return err
			}
			if stashIDFor(p.StashIDs.List(), b.Endpoint) != "" {
				continue
			}
			if err := p.LoadAliases(ctx, r.Performer); err != nil {
				return err
			}
			mine := namesOf(p.Name, p.Aliases.List())
			var match *models.ScrapedPerformer
			n := 0
			for _, rp := range remote.Performers {
				if rp == nil || rp.RemoteSiteID == nil || rp.Name == nil {
					continue
				}
				var al []string
				if rp.Aliases != nil {
					al = strings.Split(*rp.Aliases, ",")
				}
				if overlaps(mine, namesOf(*rp.Name, al)) {
					match = rp
					n++
				}
			}
			// exactly one performer of the scene has this name
			if n != 1 {
				continue
			}
			partial := models.NewPerformerPartial()
			partial.StashIDs = &models.UpdateStashIDs{
				StashIDs: []models.StashID{{StashID: *match.RemoteSiteID, Endpoint: b.Endpoint, UpdatedAt: time.Now()}},
				Mode:     models.RelationshipUpdateModeAdd,
			}
			if _, err := r.Performer.UpdatePartial(ctx, p.ID, partial); err != nil {
				return err
			}
			logger.Infof("[metadata] performer %q linked to %s (in scene %d there)", p.Name, boxLabel(b), sceneID)
			linkedP++
		}

		// studio
		if remote.Studio != nil && remote.Studio.RemoteSiteID != nil {
			st, err := r.Studio.FindBySceneID(ctx, sceneID)
			if err != nil {
				return err
			}
			if st != nil {
				if err := st.LoadStashIDs(ctx, r.Studio); err != nil {
					return err
				}
				if stashIDFor(st.StashIDs.List(), b.Endpoint) == "" {
					if err := st.LoadAliases(ctx, r.Studio); err != nil {
						return err
					}
					var al []string
					if remote.Studio.Aliases != nil {
						al = strings.Split(*remote.Studio.Aliases, ",")
					}
					if overlaps(namesOf(st.Name, st.Aliases.List()), namesOf(remote.Studio.Name, al)) {
						partial := models.NewStudioPartial()
						partial.ID = st.ID
						partial.StashIDs = &models.UpdateStashIDs{
							StashIDs: []models.StashID{{StashID: *remote.Studio.RemoteSiteID, Endpoint: b.Endpoint, UpdatedAt: time.Now()}},
							Mode:     models.RelationshipUpdateModeAdd,
						}
						if _, err := r.Studio.UpdatePartial(ctx, partial); err != nil {
							return err
						}
						logger.Infof("[metadata] studio %q linked to %s", st.Name, boxLabel(b))
						linkedS++
					}
				}
			}
		}
		return nil
	})
	return linkedP, linkedS, err
}

// ---------------------------------------------------------------- 3. performers, studios, tags

// performerFilled lists the fields a performer already has, which the
// sync must leave alone. Aliases and links are merged instead.
func performerFilled(p *models.Performer, hasImage bool) []string {
	f := []string{"name", "tags"}
	add := func(cond bool, names ...string) {
		if cond {
			f = append(f, names...)
		}
	}
	add(p.Disambiguation != "", "disambiguation")
	add(p.Gender != nil, "gender")
	add(p.Birthdate != nil, "birthdate")
	add(p.DeathDate != nil, "death_date")
	add(p.Ethnicity != "", "ethnicity")
	add(p.Country != "", "country")
	add(p.EyeColor != "", "eye_color")
	add(p.HairColor != "", "hair_color")
	add(p.Height != nil, "height")
	add(p.Weight != nil, "weight")
	add(p.Measurements != "", "measurements")
	add(p.FakeTits != "", "fake_tits")
	add(p.PenisLength != nil, "penis_length")
	add(p.Circumcised != nil, "circumcised")
	add(p.CareerStart != nil || p.CareerEnd != nil, "career_length", "career_start", "career_end")
	add(p.Tattoos != "", "tattoos")
	add(p.Piercings != "", "piercings")
	add(p.Details != "", "details")
	add(hasImage, "image")
	return f
}

func syncPerformers(ctx context.Context, boxes []*models.StashBox, before time.Time, _ *job.Progress) error {
	r := GetInstance().Repository
	var ids []int
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		ids, err = sqlite.MetadataDue(ctx, "performer", before, syncPerformerBatch,
			"EXISTS (SELECT 1 FROM performer_stash_ids s WHERE s.performer_id = x.id)")
		return err
	}); err != nil {
		return err
	}
	for i, id := range ids {
		if job.IsCancelled(ctx) {
			// only what was done counts as synced
			ids = ids[:i]
			break
		}
		if i > 0 {
			time.Sleep(300 * time.Millisecond)
		}
		for _, b := range boxes {
			var p *models.Performer
			var filled []string
			_ = r.WithReadTxn(ctx, func(ctx context.Context) error {
				var err error
				p, err = r.Performer.Find(ctx, id)
				if err != nil || p == nil {
					return err
				}
				if err := p.LoadStashIDs(ctx, r.Performer); err != nil {
					return err
				}
				has, _ := r.Performer.HasImage(ctx, id)
				filled = performerFilled(p, has)
				return nil
			})
			// only from a database it is linked to: never by name
			if p == nil || stashIDFor(p.StashIDs.List(), b.Endpoint) == "" {
				continue
			}
			t := &stashBoxBatchPerformerTagTask{box: b, performer: p, excludedFields: filled, mergeFields: []string{"aliases", "urls"}}
			t.Start(ctx)
		}
	}
	return r.WithTxn(ctx, func(ctx context.Context) error { return sqlite.MarkMetadataSynced(ctx, "performer", ids) })
}

func syncStudios(ctx context.Context, boxes []*models.StashBox, before time.Time, _ *job.Progress) error {
	r := GetInstance().Repository
	var ids []int
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		ids, err = sqlite.MetadataDue(ctx, "studio", before, syncStudioBatch,
			"x.organized = 0 AND EXISTS (SELECT 1 FROM studio_stash_ids s WHERE s.studio_id = x.id)")
		return err
	}); err != nil {
		return err
	}
	for i, id := range ids {
		if job.IsCancelled(ctx) {
			// only what was done counts as synced
			ids = ids[:i]
			break
		}
		if i > 0 {
			time.Sleep(300 * time.Millisecond)
		}
		for _, b := range boxes {
			var st *models.Studio
			filled := []string{"name"}
			_ = r.WithReadTxn(ctx, func(ctx context.Context) error {
				var err error
				st, err = r.Studio.Find(ctx, id)
				if err != nil || st == nil {
					return err
				}
				if err := st.LoadStashIDs(ctx, r.Studio); err != nil {
					return err
				}
				_ = st.LoadAliases(ctx, r.Studio)
				_ = st.LoadURLs(ctx, r.Studio)
				// these are replaced, not merged, so only filled when empty
				if len(st.URLs.List()) > 0 {
					filled = append(filled, "url", "urls")
				}
				if len(st.Aliases.List()) > 0 {
					filled = append(filled, "aliases")
				}
				if st.Details != "" {
					filled = append(filled, "details")
				}
				if st.ParentID != nil {
					filled = append(filled, "parent")
				}
				if has, _ := r.Studio.HasImage(ctx, id); has {
					filled = append(filled, "image")
				}
				return nil
			})
			if st == nil || stashIDFor(st.StashIDs.List(), b.Endpoint) == "" {
				continue
			}
			t := &stashBoxBatchStudioTagTask{box: b, studio: st, excludedFields: filled}
			t.Start(ctx)
		}
	}
	return r.WithTxn(ctx, func(ctx context.Context) error { return sqlite.MarkMetadataSynced(ctx, "studio", ids) })
}

func syncTags(ctx context.Context, boxes []*models.StashBox, before time.Time, _ *job.Progress) error {
	r := GetInstance().Repository
	var ids []int
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		ids, err = sqlite.MetadataDue(ctx, "tag", before, syncTagBatch, "")
		return err
	}); err != nil {
		return err
	}
	for i, id := range ids {
		if job.IsCancelled(ctx) {
			// only what was done counts as synced
			ids = ids[:i]
			break
		}
		if i > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		for _, b := range boxes {
			var tg *models.Tag
			// never renamed or moved in the tag tree
			filled := []string{"name", "parent"}
			_ = r.WithReadTxn(ctx, func(ctx context.Context) error {
				var err error
				tg, err = r.Tag.Find(ctx, id)
				if err != nil || tg == nil {
					return err
				}
				if err := tg.LoadStashIDs(ctx, r.Tag); err != nil {
					return err
				}
				_ = tg.LoadAliases(ctx, r.Tag)
				if tg.Description != "" {
					filled = append(filled, "description")
				}
				// aliases are replaced, not merged, so only filled when empty
				if len(tg.Aliases.List()) > 0 {
					filled = append(filled, "aliases")
				}
				return nil
			})
			if tg == nil {
				continue
			}
			// linked: by its ID there; not linked: by its exact name there
			t := &stashBoxBatchTagTagTask{box: b, tag: tg, excludedFields: filled}
			t.Start(ctx)
		}
	}
	return r.WithTxn(ctx, func(ctx context.Context) error { return sqlite.MarkMetadataSynced(ctx, "tag", ids) })
}

// ---------------------------------------------------------------- 4. markers

type tpdbMarker struct {
	Title string
	Start float64
	End   *float64
}

func num(m map[string]interface{}, keys ...string) (float64, bool) {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return v, true
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				return f, true
			}
		}
	}
	return 0, false
}

// tpdbSceneMarkers reads a scene's markers from ThePornDB (often none).
func tpdbSceneMarkers(ctx context.Context, box *models.StashBox, sceneID string) ([]tpdbMarker, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.theporndb.net/scenes/"+url.PathEscape(sceneID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+box.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Stasharr")
	res, err := tpdbClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ThePornDB answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || doc.Data == nil {
		return nil, nil
	}
	list, _ := doc.Data["markers"].([]interface{})
	var ret []tpdbMarker
	for _, x := range list {
		m, ok := x.(map[string]interface{})
		if !ok {
			continue
		}
		title := str(m, "title", "name", "tag")
		if t, ok := m["tag"].(map[string]interface{}); ok && title == "" {
			title = str(t, "name")
		}
		start, ok := num(m, "start_time", "seconds", "start", "time")
		if title == "" || !ok || start < 0 {
			continue
		}
		mk := tpdbMarker{Title: title, Start: start}
		if end, ok := num(m, "end_time", "end_seconds", "end"); ok && end > start {
			mk.End = &end
		}
		ret = append(ret, mk)
	}
	return ret, nil
}

func syncMarkers(ctx context.Context, boxes []*models.StashBox, before time.Time, _ *job.Progress) error {
	box := tpdbBox(boxes)
	if box == nil {
		return nil
	}
	r := GetInstance().Repository
	endpoint := strings.TrimRight(strings.ToLower(box.Endpoint), "/")
	var ids []int
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		ids, err = sqlite.MetadataDue(ctx, "scene-markers", before, syncMarkerBatch,
			"EXISTS (SELECT 1 FROM scene_stash_ids si WHERE si.scene_id = x.id AND rtrim(lower(si.endpoint), '/') = ?)", endpoint)
		return err
	}); err != nil {
		return err
	}
	added := 0
	for i, id := range ids {
		if job.IsCancelled(ctx) {
			// only what was done counts as synced
			ids = ids[:i]
			break
		}
		if i > 0 {
			time.Sleep(500 * time.Millisecond)
		}
		var tpdbID string
		_ = r.WithReadTxn(ctx, func(ctx context.Context) error {
			s, err := r.Scene.Find(ctx, id)
			if err != nil || s == nil {
				return err
			}
			if err := s.LoadStashIDs(ctx, r.Scene); err != nil {
				return err
			}
			tpdbID = stashIDFor(s.StashIDs.List(), box.Endpoint)
			return nil
		})
		if tpdbID == "" {
			continue
		}
		marks, err := tpdbSceneMarkers(ctx, box, tpdbID)
		if err != nil {
			logger.Debugf("[metadata] ThePornDB markers of scene %d: %v", id, err)
			continue
		}
		if len(marks) == 0 {
			continue
		}
		err = r.WithTxn(ctx, func(ctx context.Context) error {
			existing, err := r.SceneMarker.FindBySceneID(ctx, id)
			if err != nil {
				return err
			}
			for _, mk := range marks {
				key := fmt.Sprintf("%s@%.0f", strings.ToLower(mk.Title), mk.Start)
				done, err := sqlite.MarkerImported(ctx, id, key)
				if err != nil {
					return err
				}
				if done {
					continue
				}
				tagID, err := markerTag(ctx, r, mk.Title)
				if err != nil {
					return err
				}
				// one of yours already there: leave it
				dup := false
				for _, e := range existing {
					if e.PrimaryTagID == tagID && e.Seconds > mk.Start-10 && e.Seconds < mk.Start+10 {
						dup = true
					}
				}
				if !dup {
					m := models.NewSceneMarker()
					m.Title = mk.Title
					m.Seconds = mk.Start
					m.EndSeconds = mk.End
					m.PrimaryTagID = tagID
					m.SceneID = id
					if err := r.SceneMarker.Create(ctx, &m); err != nil {
						return err
					}
					existing = append(existing, &m)
					added++
				}
				if err := sqlite.MarkMarkerImported(ctx, id, key); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			logger.Warnf("[metadata] markers of scene %d: %v", id, err)
		}
	}
	if added > 0 {
		logger.Infof("[metadata] added %d marker(s) from ThePornDB", added)
	}
	return r.WithTxn(ctx, func(ctx context.Context) error { return sqlite.MarkMetadataSynced(ctx, "scene-markers", ids) })
}

// markerTag finds the tag for a marker's title by name or alias, or adds it.
func markerTag(ctx context.Context, r models.Repository, title string) (int, error) {
	if t, err := r.Tag.FindByName(ctx, title, true); err != nil {
		return 0, err
	} else if t != nil {
		return t.ID, nil
	}
	if t, err := r.Tag.FindByAlias(ctx, title, true); err != nil {
		return 0, err
	} else if t != nil {
		return t.ID, nil
	}
	t := models.NewTag()
	t.Name = title
	if err := r.Tag.Create(ctx, &models.CreateTagInput{Tag: &t}); err != nil {
		return 0, err
	}
	return t.ID, nil
}

// ---------------------------------------------------------------- 5. movies

// fillGroupFromTPDB fills in a ThePornDB movie's missing cover and details.
func fillGroupFromTPDB(ctx context.Context, groupID int, g foundGroup) {
	r := GetInstance().Repository
	var cover string
	err := r.WithTxn(ctx, func(ctx context.Context) error {
		cur, err := r.Group.Find(ctx, groupID)
		if err != nil || cur == nil {
			return err
		}
		partial := models.NewGroupPartial()
		changed := false
		if cur.Date == nil && g.Date != "" {
			if d, err := models.ParseDate(g.Date); err == nil {
				partial.Date = models.NewOptionalDate(d)
				changed = true
			}
		}
		if cur.Synopsis == "" && g.Synopsis != "" {
			partial.Synopsis = models.NewOptionalString(g.Synopsis)
			changed = true
		}
		if cur.Director == "" && g.Director != "" {
			partial.Director = models.NewOptionalString(g.Director)
			changed = true
		}
		if cur.StudioID == nil && g.Studio != "" {
			if st, err := r.Studio.FindByName(ctx, g.Studio, true); err == nil && st != nil {
				partial.StudioID = models.NewOptionalInt(st.ID)
				changed = true
			}
		}
		if changed {
			if _, err := r.Group.UpdatePartial(ctx, groupID, partial); err != nil {
				return err
			}
		}
		if has, err := r.Group.HasFrontImage(ctx, groupID); err == nil && !has {
			cover = g.FrontImage
		}
		return nil
	})
	if err != nil {
		logger.Warnf("[metadata] movie %d: %v", groupID, err)
		return
	}
	if cover != "" {
		fetchCovers(ctx, []pendingCover{{groupID, cover}})
	}
}

// ---------------------------------------------------------------- 6. duplicates

func findDuplicates(ctx context.Context, _ []*models.StashBox, _ time.Time, _ *job.Progress) error {
	r := GetInstance().Repository
	return r.WithTxn(ctx, func(ctx context.Context) error {
		if err := sqlite.CloseGoneDuplicates(ctx); err != nil {
			return err
		}
		total := 0
		for _, kind := range []string{"performer", "studio", "tag"} {
			n, err := sqlite.FindNewDuplicates(ctx, kind)
			if err != nil {
				return err
			}
			total += n
		}
		if total > 0 {
			logger.Infof("[metadata] %d possible duplicate(s) to review under Settings > Auto-import", total)
		}
		return nil
	})
}
