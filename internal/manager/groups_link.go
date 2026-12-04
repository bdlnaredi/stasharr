package manager

// Stasharr: link scenes to the movie (group) they are part of.
//
// Identify does not set groups, so after it runs, and every day after that
// for scenes still without one, Stasharr looks for the movie:
//
//  1. ThePornDB: the scene's details, found by its ThePornDB ID, when they
//     name a movie.
//  2. Scrapers: any scraper that reads one of the scene's URLs and returns
//     the movie (for example data18, Adult Empire or a studio's scraper).
//
// The movie is linked when it is already in the library (by name), or
// added with its details and cover. Scenes without a match are checked
// again a week later, as new movies are added to the sources all the time.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scraper"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/utils"
)

// how long to wait before looking again for a scene's movie
const groupRecheckAfter = 7 * 24 * time.Hour

// a backfill run looks at this many scenes at most
const groupBatchSize = 500

// foundGroup is a movie a source says the scene is part of.
type foundGroup struct {
	StoredID   *string
	Name       string
	Date       string
	Synopsis   string
	Director   string
	URLs       []string
	Studio     string
	FrontImage string // a URL or a data URL
	SceneIndex *int
	Source     string
}

func (g foundGroup) key() string { return strings.ToLower(strings.TrimSpace(g.Name)) }

// ---------------------------------------------------------------- ThePornDB

var tpdbClient = &http.Client{Timeout: 20 * time.Second}

// tpdbBox returns ThePornDB's stash-box settings, if it is set up.
func tpdbBox(boxes []*models.StashBox) *models.StashBox {
	for _, b := range boxes {
		e := strings.ToLower(b.Endpoint + " " + b.Name)
		if (strings.Contains(e, "theporndb") || strings.Contains(e, "tpdb")) && b.APIKey != "" {
			return b
		}
	}
	return nil
}

func str(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case string:
				if strings.TrimSpace(t) != "" {
					return strings.TrimSpace(t)
				}
			case float64:
				return strconv.FormatFloat(t, 'f', -1, 64)
			}
		}
	}
	return ""
}

// tpdbGroups reads a scene's details from ThePornDB and returns the movies
// they name. ThePornDB's answer is read loosely, so a change of its field
// names means nothing is found rather than an error.
func tpdbGroups(ctx context.Context, box *models.StashBox, sceneID string) ([]foundGroup, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.theporndb.net/scenes/"+sceneID, nil)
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

	// a list under "movies" or "groups", or a single "movie"
	var items []map[string]interface{}
	for _, k := range []string{"movies", "groups"} {
		if list, ok := doc.Data[k].([]interface{}); ok {
			for _, x := range list {
				if m, ok := x.(map[string]interface{}); ok {
					items = append(items, m)
				}
			}
		}
	}
	if m, ok := doc.Data["movie"].(map[string]interface{}); ok {
		items = append(items, m)
	}

	var ret []foundGroup
	for _, m := range items {
		name := str(m, "title", "name")
		if name == "" {
			continue
		}
		g := foundGroup{
			Name:       name,
			Date:       str(m, "date", "release_date"),
			Synopsis:   str(m, "description", "synopsis"),
			Director:   str(m, "director"),
			FrontImage: str(m, "poster", "image", "front_image", "background"),
			Source:     "ThePornDB",
		}
		if u := str(m, "url"); u != "" {
			g.URLs = append(g.URLs, u)
		}
		if id := str(m, "id", "_id", "uuid"); id != "" {
			g.URLs = append(g.URLs, "https://theporndb.net/movies/"+id)
		}
		if site, ok := m["site"].(map[string]interface{}); ok {
			g.Studio = str(site, "name")
		}
		if n := str(m, "scene_index", "scene_number", "order"); n != "" {
			if i, err := strconv.Atoi(n); err == nil && i > 0 {
				g.SceneIndex = &i
			}
		}
		ret = append(ret, g)
	}
	return ret, nil
}

// ---------------------------------------------------------------- scrapers

// scraperGroups asks the scrapers that read the scene's URLs for its movie.
func scraperGroups(ctx context.Context, urls []string) []foundGroup {
	cache := GetInstance().ScraperCache
	if cache == nil {
		return nil
	}
	var ret []foundGroup
	for _, u := range urls {
		content, err := cache.ScrapeURL(ctx, u, scraper.ScrapeContentTypeScene)
		if err != nil || content == nil {
			continue
		}
		var s *models.ScrapedScene
		switch t := content.(type) {
		case *models.ScrapedScene:
			s = t
		case models.ScrapedScene:
			s = &t
		}
		if s == nil {
			continue
		}
		for _, g := range s.Groups {
			if g == nil || g.Name == nil || strings.TrimSpace(*g.Name) == "" {
				continue
			}
			f := foundGroup{StoredID: g.StoredID, Name: strings.TrimSpace(*g.Name), Source: "scraper"}
			if g.Date != nil {
				f.Date = *g.Date
			}
			if g.Synopsis != nil {
				f.Synopsis = *g.Synopsis
			}
			if g.Director != nil {
				f.Director = *g.Director
			}
			f.URLs = append(f.URLs, g.URLs...)
			if g.URL != nil && *g.URL != "" {
				f.URLs = append(f.URLs, *g.URL)
			}
			if g.Studio != nil && g.Studio.Name != "" {
				f.Studio = g.Studio.Name
			}
			if g.FrontImage != nil {
				f.FrontImage = *g.FrontImage
			}
			ret = append(ret, f)
		}
		if len(ret) > 0 {
			// one scraper that knows the movie is enough
			break
		}
	}
	return ret
}

// ---------------------------------------------------------------- linking

// findSceneGroups asks every source about one scene.
func findSceneGroups(ctx context.Context, sceneID int, gi *groupIndex, searchers []*scraper.Scraper) ([]foundGroup, error) {
	mgr := GetInstance()
	r := mgr.Repository
	var urls []string
	var tpdbID string
	info := sceneInfo{Studios: gi.studios}
	for _, p := range mgr.Config.GetStashPaths() {
		info.Roots = append(info.Roots, p.Path)
	}
	box := tpdbBox(mgr.Config.GetStashBoxes())
	err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		s, err := r.Scene.Find(ctx, sceneID)
		if err != nil || s == nil {
			return err
		}
		if err := s.LoadURLs(ctx, r.Scene); err != nil {
			return err
		}
		if err := s.LoadStashIDs(ctx, r.Scene); err != nil {
			return err
		}
		urls = s.URLs.List()
		info.Title = s.Title
		info.Path = s.Path
		if s.StudioID != nil {
			if st, err := r.Studio.Find(ctx, *s.StudioID); err == nil && st != nil {
				info.Studio = st.Name
			}
		}
		if err := s.LoadPerformerIDs(ctx, r.Scene); err == nil {
			if ps, err := r.Performer.FindMany(ctx, s.PerformerIDs.List()); err == nil {
				for _, p := range ps {
					if p != nil {
						info.Performers = append(info.Performers, p.Name)
					}
				}
			}
		}
		if n, err := sqlite.FolderSceneCount(ctx, sceneID); err == nil {
			info.FolderCount = n
		}
		if box != nil {
			for _, id := range s.StashIDs.List() {
				if strings.EqualFold(strings.TrimRight(id.Endpoint, "/"), strings.TrimRight(box.Endpoint, "/")) {
					tpdbID = id.StashID
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var found []foundGroup
	if box != nil && tpdbID != "" {
		g, err := tpdbGroups(ctx, box, tpdbID)
		if err != nil {
			logger.Debugf("[groups] ThePornDB, scene %d: %v", sceneID, err)
		}
		found = append(found, g...)
	}
	if len(found) == 0 && len(urls) > 0 {
		found = append(found, scraperGroups(ctx, urls)...)
	}
	// a movie the scrapers only named: read its own page for the details
	for i := range found {
		if found[i].StoredID == nil {
			if _, ok := gi.find(found[i].Name); !ok {
				fillGroupDetails(ctx, &found[i])
			}
		}
	}

	// the title, file name and folder
	if len(found) == 0 && mgr.Config.GetGroupsFromNames() {
		for _, h := range nameHints(info) {
			// a movie already in the library
			if id, ok := gi.find(h.Name); ok {
				sid := strconv.Itoa(id)
				found = append(found, foundGroup{StoredID: &sid, Name: h.Name, SceneIndex: h.SceneIndex, Source: h.From})
				break
			}
			// a movie the scrapers know
			if f := searchMovie(ctx, h.Name, searchers); f != nil {
				if f.SceneIndex == nil {
					f.SceneIndex = h.SceneIndex
				}
				found = append(found, *f)
				break
			}
			// only the name: from a scene number or a folder of scenes
			if h.Strong {
				found = append(found, foundGroup{Name: h.Name, SceneIndex: h.SceneIndex, Source: h.From})
				break
			}
		}
	}

	// the same movie from two sources counts once
	seen := map[string]bool{}
	var ret []foundGroup
	for _, g := range found {
		if g.key() == "" || seen[g.key()] {
			continue
		}
		seen[g.key()] = true
		ret = append(ret, g)
	}
	return ret, nil
}

// groupIDFor finds the movie in the library, or adds it.
func groupIDFor(ctx context.Context, r models.Repository, gi *groupIndex, g foundGroup) (int, bool, error) {
	if g.StoredID != nil {
		if id, err := strconv.Atoi(*g.StoredID); err == nil {
			return id, false, nil
		}
	}
	// by name or alias, ignoring case, punctuation and "Vol."/"Volume"
	if id, ok := gi.find(g.Name); ok {
		return id, false, nil
	}
	existing, err := r.Group.FindByName(ctx, g.Name, true)
	if err != nil {
		return 0, false, err
	}
	if existing != nil {
		return existing.ID, false, nil
	}

	n := models.NewGroup()
	n.Name = g.Name
	n.Synopsis = g.Synopsis
	n.Director = g.Director
	if g.Date != "" {
		if d, err := models.ParseDate(g.Date); err == nil {
			n.Date = &d
		}
	}
	if g.Studio != "" {
		if st, err := r.Studio.FindByName(ctx, g.Studio, true); err == nil && st != nil {
			n.StudioID = &st.ID
		}
	}
	if len(g.URLs) > 0 {
		n.URLs = models.NewRelatedStrings(g.URLs)
	}
	if err := r.Group.Create(ctx, &n); err != nil {
		return 0, false, err
	}
	gi.add(n.ID, n.Name)
	return n.ID, true, nil
}

// LinkSceneGroups looks up the movie of each scene and links it. It
// returns how many scenes were linked.
func LinkSceneGroups(ctx context.Context, sceneIDs []int, progress *job.Progress) int {
	mgr := GetInstance()
	r := mgr.Repository
	linked := 0
	gi := loadGroupIndex(ctx)
	searchers := movieSearchScrapers()
	if progress != nil {
		progress.SetTotal(len(sceneIDs))
	}
	for i, id := range sceneIDs {
		if job.IsCancelled(ctx) {
			break
		}
		if i > 0 {
			// be gentle with ThePornDB and the scraped sites
			time.Sleep(time.Second)
		}
		found, err := findSceneGroups(ctx, id, gi, searchers)
		if err != nil {
			logger.Warnf("[groups] scene %d: %v", id, err)
		}

		var covers []struct {
			id  int
			img string
		}
		err = r.WithTxn(ctx, func(ctx context.Context) error {
			if len(found) == 0 {
				return sqlite.MarkGroupCheck(ctx, id, false)
			}
			s, err := r.Scene.Find(ctx, id)
			if err != nil || s == nil {
				return err
			}
			if err := s.LoadGroups(ctx, r.Scene); err != nil {
				return err
			}
			have := map[int]bool{}
			for _, g := range s.Groups.List() {
				have[g.GroupID] = true
			}
			var add []models.GroupsScenes
			for _, g := range found {
				gid, created, err := groupIDFor(ctx, r, gi, g)
				if err != nil {
					return err
				}
				if created && g.FrontImage != "" {
					covers = append(covers, struct {
						id  int
						img string
					}{gid, g.FrontImage})
				}
				if !have[gid] {
					have[gid] = true
					add = append(add, models.GroupsScenes{GroupID: gid, SceneIndex: g.SceneIndex})
					logger.Infof("[groups] scene %d is part of %q (%s)", id, g.Name, g.Source)
				}
			}
			if len(add) > 0 {
				partial := models.NewScenePartial()
				partial.GroupIDs = &models.UpdateGroupIDs{Groups: add, Mode: models.RelationshipUpdateModeAdd}
				if _, err := r.Scene.UpdatePartial(ctx, id, partial); err != nil {
					return err
				}
			}
			return sqlite.MarkGroupCheck(ctx, id, true)
		})
		if err != nil {
			logger.Warnf("[groups] scene %d: %v", id, err)
		} else if len(found) > 0 {
			linked++
		}

		// covers are fetched outside the transaction, as they can be slow
		for _, c := range covers {
			img, err := utils.ProcessImageInput(ctx, c.img)
			if err != nil || len(img) == 0 {
				continue
			}
			_ = r.WithTxn(ctx, func(ctx context.Context) error {
				return r.Group.UpdateFrontImage(ctx, c.id, img)
			})
		}
		if progress != nil {
			progress.Increment()
		}
	}
	return linked
}

// StartGroupBackfill looks up the movie of scenes that have none: never
// checked ones, and ones last checked over a week ago (or all of them when
// again is true). It returns the job ID.
func (s *Manager) StartGroupBackfill(ctx context.Context, again bool) int {
	return s.JobManager.Add(ctx, "Finding the movies scenes are part of", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		before := time.Now().Add(-groupRecheckAfter)
		if again {
			before = time.Now()
		}
		var ids []int
		err := s.Repository.WithReadTxn(ctx, func(ctx context.Context) error {
			var err error
			ids, err = sqlite.ScenesNeedingGroups(ctx, before, groupBatchSize)
			return err
		})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			logger.Info("[groups] every matched scene already has its movie, or was checked recently")
			return nil
		}
		if tpdbBox(s.Config.GetStashBoxes()) == nil && s.ScraperCache == nil {
			return errors.New("add ThePornDB (with its API key) under Settings > Metadata Providers, or scrapers, to find movies")
		}
		n := LinkSceneGroups(ctx, ids, progress)
		logger.Infof("[groups] linked %d of %d scene(s) to their movie", n, len(ids))
		return nil
	}))
}
