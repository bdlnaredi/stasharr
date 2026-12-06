package manager

// Stasharr: link scenes to the movies (groups) they are part of.
//
// Identify does not set groups, so after it runs, and later for scenes still
// due a look, Stasharr asks ThePornDB, the scrapers of the scene's own pages
// and (from the scene's title, file and folder names) the movies you have
// and the movie scrapers. Firm evidence links on its own; anything less is a
// suggestion to review. See "linking" below.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scraper"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/stashbox"
	"github.com/stashapp/stash/pkg/utils"
)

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
	// the movie's ThePornDB ID, when it came from ThePornDB
	TPDBID string `json:",omitempty"`
}

// ---------------------------------------------------------------- ThePornDB

// shares ThePornDB's request limit with identify and the metadata sync
var tpdbClient = stashbox.LimitedClient("https://api.theporndb.net", 0, 20*time.Second)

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
		if g, ok := tpdbMovieGroup(m); ok {
			ret = append(ret, g)
		}
	}
	return ret, nil
}

type tpdbMovie struct {
	g    foundGroup
	cast []string
}

// tpdbSearchMovies searches ThePornDB's movies by name.
func tpdbSearchMovies(ctx context.Context, box *models.StashBox, name string) ([]tpdbMovie, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.theporndb.net/movies?parse="+url.QueryEscape(name)+"&per_page=10", nil)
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
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ThePornDB answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, nil
	}
	var ret []tpdbMovie
	for _, m := range doc.Data {
		g, ok := tpdbMovieGroup(m)
		if !ok {
			continue
		}
		var cast []string
		if list, ok := m["performers"].([]interface{}); ok {
			for _, x := range list {
				p, ok := x.(map[string]interface{})
				if !ok {
					continue
				}
				if n := str(p, "name"); n != "" {
					cast = append(cast, n)
				}
				// the performer's main name, when listed under another
				if parent, ok := p["parent"].(map[string]interface{}); ok {
					if n := str(parent, "name"); n != "" {
						cast = append(cast, n)
					}
				}
			}
		}
		ret = append(ret, tpdbMovie{g: g, cast: cast})
	}
	return ret, nil
}

// tpdbMovieGroup reads one ThePornDB movie.
func tpdbMovieGroup(m map[string]interface{}) (foundGroup, bool) {
	name := str(m, "title", "name")
	if name == "" {
		return foundGroup{}, false
	}
	g := foundGroup{
		Name:     name,
		Date:     str(m, "date", "release_date"),
		Synopsis: str(m, "description", "synopsis"),
		Director: str(m, "director"),
		Source:   "ThePornDB",
	}
	if posters, ok := m["posters"].(map[string]interface{}); ok {
		g.FrontImage = str(posters, "large", "medium", "small")
	}
	if g.FrontImage == "" {
		g.FrontImage = str(m, "poster", "image", "front_image", "background")
	}
	if g.Director == "" {
		if ds, ok := m["directors"].([]interface{}); ok && len(ds) > 0 {
			if d, ok := ds[0].(map[string]interface{}); ok {
				g.Director = str(d, "name")
			}
		}
	}
	if u := str(m, "url"); u != "" {
		g.URLs = append(g.URLs, u)
	}
	if id := str(m, "id", "uuid", "_id"); id != "" {
		g.TPDBID = id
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
	return g, true
}

// tpdbListed is a scene ThePornDB lists in a movie.
type tpdbListed struct {
	IDs   []string // its ThePornDB IDs (the id, and the old number)
	Index *int
}

// ThePornDB often lists a movie's scenes late or never, so a movie's
// listing only ever adds evidence: a scene missing from it proves nothing.
var (
	tpdbMovieScenesMu    sync.Mutex
	tpdbMovieScenesCache = map[string][]tpdbListed{}
	// the movie's details from the same page
	tpdbMovieDetailsCache = map[string]*foundGroup{}
)

// tpdbMovieDetails returns a ThePornDB movie's details, read with its
// scene listing.
func tpdbMovieDetails(ctx context.Context, box *models.StashBox, movieID string) *foundGroup {
	tpdbMovieScenes(ctx, box, movieID)
	tpdbMovieScenesMu.Lock()
	defer tpdbMovieScenesMu.Unlock()
	return tpdbMovieDetailsCache[movieID]
}

// tpdbMovieScenes reads the scenes ThePornDB lists in a movie (often none).
func tpdbMovieScenes(ctx context.Context, box *models.StashBox, movieID string) []tpdbListed {
	tpdbMovieScenesMu.Lock()
	if l, ok := tpdbMovieScenesCache[movieID]; ok {
		tpdbMovieScenesMu.Unlock()
		return l
	}
	tpdbMovieScenesMu.Unlock()

	var ret []tpdbListed
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.theporndb.net/movies/"+url.PathEscape(movieID), nil)
	if err == nil {
		req.Header.Set("Authorization", "Bearer "+box.APIKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "Stasharr")
		if res, err := tpdbClient.Do(req); err == nil {
			body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
			res.Body.Close()
			var doc struct {
				Data map[string]interface{} `json:"data"`
			}
			if res.StatusCode == http.StatusOK && json.Unmarshal(body, &doc) == nil && doc.Data != nil {
				if g, ok := tpdbMovieGroup(doc.Data); ok {
					tpdbMovieScenesMu.Lock()
					tpdbMovieDetailsCache[movieID] = &g
					tpdbMovieScenesMu.Unlock()
				}
				if list, ok := doc.Data["scenes"].([]interface{}); ok {
					for _, x := range list {
						m, ok := x.(map[string]interface{})
						if !ok {
							continue
						}
						var l tpdbListed
						for _, k := range []string{"id", "uuid", "_id"} {
							if v := str(m, k); v != "" {
								l.IDs = append(l.IDs, v)
							}
						}
						if n := str(m, "scene_index", "scene_number", "order", "position"); n != "" {
							if i, err := strconv.Atoi(n); err == nil && i > 0 {
								l.Index = &i
							}
						}
						if len(l.IDs) > 0 {
							ret = append(ret, l)
						}
					}
				}
			}
		}
	}
	tpdbMovieScenesMu.Lock()
	tpdbMovieScenesCache[movieID] = ret
	tpdbMovieScenesMu.Unlock()
	return ret
}

// listedIn finds a ThePornDB scene ID in a movie's listing.
func listedIn(list []tpdbListed, sceneID string) (bool, *int) {
	for _, l := range list {
		for _, id := range l.IDs {
			if strings.EqualFold(id, sceneID) {
				return true, l.Index
			}
		}
	}
	return false, nil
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
//
// A scene need not be part of any movie, a movie's listing need not show
// all its scenes, and a scene can be in several movies (compilations). So:
//
//   - Every source is asked, and every movie found is kept.
//   - Only firm evidence links on its own ("sure"): ThePornDB listing the
//     scene in the movie, the scraper of the scene's own page naming it, or
//     a name in the title or file that matches a movie sharing the scene's
//     studio or a performer.
//   - Anything less is a suggestion, linked only when approved, and a movie
//     is never added from a name alone.
//   - Rejected suggestions and undone links are never made again.

// candidate is a movie the scene may be part of, and why.
type candidate struct {
	foundGroup
	// an existing movie
	GroupID *int
	Sure    bool
	Reason  string
}

func (c candidate) nameKey() string { return normalName(c.Name) }

// sceneFacts are what the sources are checked against.
type sceneFacts struct {
	sceneInfo
	PerformerIDs []int
	URLs         []string
	TPDBID       string
}

func loadSceneFacts(ctx context.Context, sceneID int, gi *groupIndex) (*sceneFacts, error) {
	mgr := GetInstance()
	r := mgr.Repository
	f := &sceneFacts{sceneInfo: sceneInfo{Studios: gi.studios}}
	for _, p := range mgr.Config.GetStashPaths() {
		f.Roots = append(f.Roots, p.Path)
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
		f.URLs = s.URLs.List()
		f.Title = s.Title
		f.Path = s.Path
		if s.StudioID != nil {
			if st, err := r.Studio.Find(ctx, *s.StudioID); err == nil && st != nil {
				f.Studio = st.Name
			}
		}
		if err := s.LoadPerformerIDs(ctx, r.Scene); err == nil {
			f.PerformerIDs = s.PerformerIDs.List()
			if ps, err := r.Performer.FindMany(ctx, f.PerformerIDs); err == nil {
				for _, p := range ps {
					if p != nil {
						f.Performers = append(f.Performers, p.Name)
					}
				}
			}
		}
		if n, err := sqlite.FolderSceneCount(ctx, sceneID); err == nil {
			f.FolderCount = n
		}
		if box != nil {
			for _, id := range s.StashIDs.List() {
				if strings.EqualFold(strings.TrimRight(id.Endpoint, "/"), strings.TrimRight(box.Endpoint, "/")) {
					f.TPDBID = id.StashID
				}
			}
		}
		return nil
	})
	return f, err
}

func urlHost(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return strings.TrimPrefix(p.Host, "www.")
	}
	return "the scene's page"
}

// isEmpireURL tells whether a link is on Adult DVD Empire.
func isEmpireURL(u string) bool {
	h := strings.ToLower(urlHost(u))
	return strings.Contains(h, "adultempire") || strings.Contains(h, "adultdvdempire")
}

// isEmpireScraper tells whether a movie scraper is Adult DVD Empire's.
func isEmpireScraper(sc *scraper.Scraper) bool {
	n := strings.ToLower(sc.ID + " " + sc.Name)
	return strings.Contains(n, "adultempire") || strings.Contains(n, "adult empire") || strings.Contains(n, "adultdvdempire")
}

// findSceneGroups asks the sources about one scene, in order of
// preference, and stops at the first that is sure of a movie (keeping
// every movie it names, as a scene can be in several):
//
//  1. ThePornDB: the scene's own listing, then its movies searched by the
//     name in the title or file, confirmed by cast or studio
//  2. the studio: the scrapers of the scene's own pages
//  3. Adult DVD Empire: the scene's page there, then its movie search
//  4. the rest: movies you have, other movie scrapers, and names alone
//
// Unsure finds along the way become suggestions.
func findSceneGroups(ctx context.Context, sceneID int, gi *groupIndex, searchers []*scraper.Scraper) ([]candidate, error) {
	mgr := GetInstance()
	f, err := loadSceneFacts(ctx, sceneID, gi)
	if err != nil {
		return nil, err
	}
	useNames := mgr.Config.GetGroupsFromNames()
	var hints []nameHint
	if useNames {
		hints = nameHints(f.sceneInfo)
	}
	var empire, others []*scraper.Scraper
	for _, sc := range searchers {
		if isEmpireScraper(sc) {
			empire = append(empire, sc)
		} else {
			others = append(others, sc)
		}
	}

	var found []candidate
	sure := func() bool {
		for _, c := range found {
			if c.Sure {
				return true
			}
		}
		return false
	}
	fromPages := func(urls []string, label string) {
		for _, u := range urls {
			for _, g := range scraperGroups(ctx, []string{u}) {
				found = append(found, candidate{foundGroup: g, Sure: true, Reason: label + " (" + urlHost(u) + ") names the movie."})
			}
		}
	}
	searchNames := func(scrapers []*scraper.Scraper) {
		if len(scrapers) == 0 {
			return
		}
		for _, h := range hints {
			if c := fromSearch(ctx, h, f, scrapers); c != nil {
				found = append(found, *c)
				if c.Sure {
					return
				}
			}
		}
	}

	// 1. ThePornDB
	if box := tpdbBox(mgr.Config.GetStashBoxes()); box != nil {
		if f.TPDBID != "" {
			gs, err := tpdbGroups(ctx, box, f.TPDBID)
			if err != nil {
				logger.Debugf("[groups] ThePornDB, scene %d: %v", sceneID, err)
			}
			for _, g := range gs {
				found = append(found, candidate{foundGroup: g, Sure: true, Reason: "ThePornDB lists this scene in the movie."})
			}
		}
		if !sure() {
			for _, h := range hints {
				if c := fromTPDBSearch(ctx, box, h, f); c != nil {
					found = append(found, *c)
					if c.Sure {
						break
					}
				}
			}
		}
	}

	// 2. the studio's own page of the scene
	if !sure() {
		var studioPages []string
		for _, u := range f.URLs {
			if !isEmpireURL(u) {
				studioPages = append(studioPages, u)
			}
		}
		fromPages(studioPages, "The scene's page")
	}

	// 3. Adult DVD Empire
	if !sure() {
		var empirePages []string
		for _, u := range f.URLs {
			if isEmpireURL(u) {
				empirePages = append(empirePages, u)
			}
		}
		fromPages(empirePages, "Adult DVD Empire's page of the scene")
	}
	if !sure() {
		searchNames(empire)
	}

	// 4. the rest
	if !sure() && useNames {
		have := map[string]bool{}
		for _, c := range found {
			have[c.nameKey()] = true
		}
		for _, h := range hints {
			if have[normalName(h.Name)] {
				continue
			}
			if c := fromLibrary(ctx, h, f, gi); c != nil {
				found = append(found, *c)
				have[c.nameKey()] = true
			}
		}
		if !sure() {
			searchNames(others)
		}
		if !sure() {
			for _, h := range hints {
				// a name alone is only ever a suggestion
				if h.Strong && !have[normalName(h.Name)] {
					found = append(found, candidate{
						foundGroup: foundGroup{Name: h.Name, SceneIndex: h.SceneIndex, Source: h.From},
						Reason:     "Only the " + h.From + " names it; no source or movie of yours confirms it.",
					})
					have[normalName(h.Name)] = true
				}
			}
		}
	}

	// movies a source only named: details from their own page
	for i := range found {
		if found[i].Sure && found[i].StoredID == nil && found[i].GroupID == nil {
			if _, ok := gi.match(found[i].Name, found[i].Studio); !ok {
				fillGroupDetails(ctx, &found[i].foundGroup)
			}
		}
	}

	// once the first sure source answered, unsure finds of the same name
	// give way; the same movie from two sources counts once
	byKey := map[string]int{}
	var ret []candidate
	for _, c := range found {
		k := c.nameKey()
		if k == "" {
			continue
		}
		if i, ok := byKey[k]; ok {
			if c.Sure && !ret[i].Sure {
				ret[i] = c
			}
			continue
		}
		byKey[k] = len(ret)
		ret = append(ret, c)
	}
	return ret, nil
}

// fromTPDBSearch searches ThePornDB's movies for a name. It is sure only
// when the movie's cast includes a performer of the scene, or the studio
// is the same and the scene number was given.
func fromTPDBSearch(ctx context.Context, box *models.StashBox, h nameHint, f *sceneFacts) *candidate {
	results, err := tpdbSearchMovies(ctx, box, h.Name)
	if err != nil {
		logger.Debugf("[groups] ThePornDB movie search %q: %v", h.Name, err)
		return nil
	}
	var unsure *candidate
	for _, m := range results {
		if !similar(m.g.Name, h.Name) {
			continue
		}
		g := m.g
		if g.SceneIndex == nil {
			g.SceneIndex = h.SceneIndex
		}
		c := candidate{foundGroup: g}
		// the movie's page lists this very scene (when it lists any)
		if f.TPDBID != "" && g.TPDBID != "" {
			if ok, idx := listedIn(tpdbMovieScenes(ctx, box, g.TPDBID), f.TPDBID); ok {
				if idx != nil {
					c.SceneIndex = idx
				}
				c.Sure = true
				c.Reason = "ThePornDB lists this scene in the movie named in the " + h.From + "."
				return &c
			}
		}
		if p := sharedName(f.Performers, m.cast); p != "" {
			c.Sure = true
			c.Reason = "ThePornDB has the movie named in the " + h.From + ", and " + p + " is in it."
			return &c
		}
		if f.Studio != "" && g.Studio != "" && normalName(f.Studio) == normalName(g.Studio) && h.SceneIndex != nil {
			c.Sure = true
			c.Reason = "ThePornDB has the movie named in the " + h.From + ", from the same studio (" + f.Studio + ")."
			return &c
		}
		if unsure == nil {
			c.Reason = "ThePornDB has a movie with the name in the " + h.From + ", but its cast and studio do not confirm this scene is in it."
			unsure = &c
		}
	}
	return unsure
}

// fromLibrary matches a name to a movie already in the library. It is sure
// only when that movie has the scene's studio or one of its performers.
func fromLibrary(ctx context.Context, h nameHint, f *sceneFacts, gi *groupIndex) *candidate {
	entries := gi.findAll(h.Name)
	if len(entries) == 0 {
		return nil
	}
	r := GetInstance().Repository
	studio := normalName(f.Studio)
	for _, e := range entries {
		id := e.ID
		if studio != "" && e.Studio == studio {
			return &candidate{foundGroup: foundGroup{Name: h.Name, SceneIndex: h.SceneIndex, Source: h.From}, GroupID: &id, Sure: true,
				Reason: "The " + h.From + " names a movie you have from the same studio (" + f.Studio + ")."}
		}
		shares := false
		_ = r.WithReadTxn(ctx, func(ctx context.Context) error {
			var err error
			shares, err = sqlite.GroupSharesPerformer(ctx, id, f.PerformerIDs)
			return err
		})
		if shares {
			return &candidate{foundGroup: foundGroup{Name: h.Name, SceneIndex: h.SceneIndex, Source: h.From}, GroupID: &id, Sure: true,
				Reason: "The " + h.From + " names a movie you have with a performer of this scene."}
		}
	}
	id := entries[0].ID
	why := "The " + h.From + " names a movie you have, but it shares no studio or performer with this scene."
	if len(entries) > 1 {
		why = "The " + h.From + " names " + strconv.Itoa(len(entries)) + " movies you have; none shares a studio or performer with this scene."
	}
	return &candidate{foundGroup: foundGroup{Name: h.Name, SceneIndex: h.SceneIndex, Source: h.From}, GroupID: &id, Reason: why}
}

// fromSearch looks a name up with the movie scrapers. It is sure only when
// the movie's cast includes a performer of the scene, or the studio is the
// same and the scene number was given.
func fromSearch(ctx context.Context, h nameHint, f *sceneFacts, searchers []*scraper.Scraper) *candidate {
	if len(searchers) == 0 {
		return nil
	}
	g, cast := searchMovie(ctx, h.Name, searchers)
	if g == nil {
		return nil
	}
	if g.SceneIndex == nil {
		g.SceneIndex = h.SceneIndex
	}
	c := &candidate{foundGroup: *g}
	if p := sharedName(f.Performers, cast); p != "" {
		c.Sure = true
		c.Reason = g.Source + " found the movie named in the " + h.From + ", and " + p + " is in it."
	} else if f.Studio != "" && g.Studio != "" && normalName(f.Studio) == normalName(g.Studio) && h.SceneIndex != nil {
		c.Sure = true
		c.Reason = g.Source + " found the movie named in the " + h.From + ", from the same studio (" + f.Studio + ")."
	} else {
		c.Reason = g.Source + " found a movie with the name in the " + h.From + ", but its cast and studio do not confirm this scene is in it."
	}
	return c
}

// groupIDFor finds the movie in the library, or adds it. Two movies of the
// same name from different studios are kept apart.
func groupIDFor(ctx context.Context, r models.Repository, gi *groupIndex, g foundGroup) (int, bool, error) {
	if g.StoredID != nil {
		if id, err := strconv.Atoi(*g.StoredID); err == nil {
			return id, false, nil
		}
	}
	if id, ok := gi.match(g.Name, g.Studio); ok {
		return id, false, nil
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
	gi.add(n.ID, n.Name, g.Studio)
	return n.ID, true, nil
}

type pendingCover struct {
	id  int
	img string
}

// addSceneToGroup links a scene to a movie (keeping its other movies).
func addSceneToGroup(ctx context.Context, r models.Repository, sceneID, groupID int, index *int) error {
	partial := models.NewScenePartial()
	partial.GroupIDs = &models.UpdateGroupIDs{Groups: []models.GroupsScenes{{GroupID: groupID, SceneIndex: index}}, Mode: models.RelationshipUpdateModeAdd}
	_, err := r.Scene.UpdatePartial(ctx, sceneID, partial)
	return err
}

func fetchCovers(ctx context.Context, covers []pendingCover) {
	r := GetInstance().Repository
	for _, c := range covers {
		img, err := utils.ProcessImageInput(ctx, c.img)
		if err != nil || len(img) == 0 {
			continue
		}
		_ = r.WithTxn(ctx, func(ctx context.Context) error {
			return r.Group.UpdateFrontImage(ctx, c.id, img)
		})
	}
}

// LinkSceneGroups looks up the movies of each scene, links the sure ones
// and suggests the rest. It returns how many scenes got a movie.
func LinkSceneGroups(ctx context.Context, sceneIDs []int, progress *job.Progress) int {
	mgr := GetInstance()
	r := mgr.Repository
	linked, suggested := 0, 0
	gi := loadGroupIndex(ctx)
	searchers := movieSearchScrapers()
	swept := map[int]bool{}
	// ThePornDB listings read fresh each run
	tpdbMovieScenesMu.Lock()
	tpdbMovieScenesCache = map[string][]tpdbListed{}
	tpdbMovieDetailsCache = map[string]*foundGroup{}
	tpdbMovieScenesMu.Unlock()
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

		var covers []pendingCover
		var sweeps []tpdbSweep
		gotOne := false
		err = r.WithTxn(ctx, func(ctx context.Context) error {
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
			for _, c := range found {
				status, err := sqlite.GroupLinkStatus(ctx, id, c.nameKey())
				if err != nil {
					return err
				}
				// rejected or undone: never again; linked or approved: done
				if status == sqlite.GroupLinkRejected || status == sqlite.GroupLinkLinked || status == sqlite.GroupLinkApproved {
					continue
				}
				if !c.Sure {
					if status == sqlite.GroupLinkSuggested {
						continue
					}
					data, _ := json.Marshal(c.foundGroup)
					ds := string(data)
					if err := sqlite.AddGroupLink(ctx, sqlite.SceneGroupLink{
						SceneID: id, GroupID: c.GroupID, GroupName: c.Name, NameKey: c.nameKey(), SceneIndex: c.SceneIndex,
						Source: c.Source, Reason: c.Reason, Status: sqlite.GroupLinkSuggested, Data: &ds,
					}); err != nil {
						return err
					}
					suggested++
					continue
				}
				gid := 0
				created := false
				if c.GroupID != nil {
					gid = *c.GroupID
				} else if gid, created, err = groupIDFor(ctx, r, gi, c.foundGroup); err != nil {
					return err
				}
				if created && c.FrontImage != "" {
					covers = append(covers, pendingCover{gid, c.FrontImage})
				}
				if c.TPDBID != "" {
					sweeps = append(sweeps, tpdbSweep{GroupID: gid, Name: c.Name, TPDBID: c.TPDBID})
				}
				if !have[gid] {
					have[gid] = true
					if err := addSceneToGroup(ctx, r, id, gid, c.SceneIndex); err != nil {
						return err
					}
					logger.Infof("[groups] scene %d is part of %q: %s", id, c.Name, c.Reason)
				}
				gotOne = true
				g := gid
				if status == sqlite.GroupLinkSuggested {
					// a suggestion now confirmed by a surer source
					if err := sqlite.ConfirmSuggestion(ctx, id, c.nameKey(), g, c.Reason, created); err != nil {
						return err
					}
					continue
				}
				if err := sqlite.AddGroupLink(ctx, sqlite.SceneGroupLink{
					SceneID: id, GroupID: &g, GroupName: c.Name, NameKey: c.nameKey(), SceneIndex: c.SceneIndex,
					Source: c.Source, Reason: c.Reason, Status: sqlite.GroupLinkLinked, CreatedGroup: created,
				}); err != nil {
					return err
				}
			}
			return sqlite.MarkGroupCheck(ctx, id, gotOne || len(have) > 0)
		})
		if err != nil {
			logger.Warnf("[groups] scene %d: %v", id, err)
		} else if gotOne {
			linked++
		}
		fetchCovers(ctx, covers)
		// the movie's other scenes ThePornDB lists
		if box := tpdbBox(mgr.Config.GetStashBoxes()); box != nil {
			for _, w := range sweeps {
				if !swept[w.GroupID] {
					swept[w.GroupID] = true
					linked += sweepTPDBMovie(ctx, box, w)
				}
			}
		}
		if progress != nil {
			progress.Increment()
		}
	}
	if suggested > 0 {
		logger.Infof("[groups] %d movie suggestion(s) to review under Settings > Auto-import", suggested)
	}
	return linked
}

// StartGroupBackfill looks up the movies of scenes that are due: never
// checked scenes, scenes not found whose next try is due (all of them
// when again is true), and linked scenes due their twice-yearly look for
// further movies. It returns the job ID.
func (s *Manager) StartGroupBackfill(ctx context.Context, again bool) int {
	return s.JobManager.Add(ctx, "Finding the movies scenes are part of", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		var ids []int
		err := s.Repository.WithReadTxn(ctx, func(ctx context.Context) error {
			var err error
			ids, err = sqlite.ScenesNeedingGroups(ctx, again, groupBatchSize)
			return err
		})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			logger.Info("[groups] no scenes are due a movie look-up")
			if m := sweepDueTPDBMovies(ctx); m > 0 {
				logger.Infof("[groups] %d scene(s) linked from ThePornDB movie listings", m)
			}
			return nil
		}
		if tpdbBox(s.Config.GetStashBoxes()) == nil && s.ScraperCache == nil {
			return errors.New("add ThePornDB (with its API key) under Settings > Metadata Providers, or scrapers, to find movies")
		}
		n := LinkSceneGroups(ctx, ids, progress)
		logger.Infof("[groups] %d of %d scene(s) got a movie", n, len(ids))
		if m := sweepDueTPDBMovies(ctx); m > 0 {
			logger.Infof("[groups] %d more scene(s) linked from ThePornDB movie listings", m)
		}
		return nil
	}))
}

// ---------------------------------------------------------------- review

// ReviewGroupLink approves or rejects a suggestion. Approving adds the
// movie when it is not in the library yet.
func ReviewGroupLink(ctx context.Context, linkID int, approve bool) error {
	r := GetInstance().Repository
	var covers []pendingCover
	err := r.WithTxn(ctx, func(ctx context.Context) error {
		l, err := sqlite.GroupLink(ctx, linkID)
		if err != nil {
			return err
		}
		if l == nil || l.Status != sqlite.GroupLinkSuggested {
			return errors.New("this suggestion is no longer waiting for review")
		}
		if !approve {
			return sqlite.SetGroupLinkStatus(ctx, linkID, sqlite.GroupLinkRejected, nil)
		}
		gid := 0
		created := false
		if l.GroupID != nil {
			gid = *l.GroupID
		} else {
			var g foundGroup
			if l.Data != nil {
				_ = json.Unmarshal([]byte(*l.Data), &g)
			}
			if g.Name == "" {
				g.Name = l.GroupName
			}
			gi := loadGroupIndex(ctx)
			if gid, created, err = groupIDFor(ctx, r, gi, g); err != nil {
				return err
			}
			if created && g.FrontImage != "" {
				covers = append(covers, pendingCover{gid, g.FrontImage})
			}
		}
		if err := addSceneToGroup(ctx, r, l.SceneID, gid, l.SceneIndex); err != nil {
			return err
		}
		if err := sqlite.SetGroupLinkStatus(ctx, linkID, sqlite.GroupLinkApproved, &gid); err != nil {
			return err
		}
		if created {
			if err := sqlite.SetGroupLinkCreated(ctx, linkID); err != nil {
				return err
			}
		}
		return sqlite.MarkGroupCheck(ctx, l.SceneID, true)
	})
	if err == nil {
		fetchCovers(ctx, covers)
	}
	return err
}

// UndoGroupLink takes a scene out of a movie Stasharr linked it to, and
// never links them again. A movie Stasharr added that is left with no
// scenes is deleted.
func UndoGroupLink(ctx context.Context, linkID int) error {
	r := GetInstance().Repository
	return r.WithTxn(ctx, func(ctx context.Context) error {
		l, err := sqlite.GroupLink(ctx, linkID)
		if err != nil {
			return err
		}
		if l == nil || (l.Status != sqlite.GroupLinkLinked && l.Status != sqlite.GroupLinkApproved) {
			return errors.New("this link was already undone")
		}
		if l.GroupID != nil {
			if err := sqlite.RemoveSceneFromGroup(ctx, l.SceneID, *l.GroupID); err != nil {
				return err
			}
			if l.CreatedGroup {
				if n, err := sqlite.GroupSceneCount(ctx, *l.GroupID); err == nil && n == 0 {
					if err := r.Group.Destroy(ctx, *l.GroupID); err != nil {
						return err
					}
				}
			}
		}
		return sqlite.SetGroupLinkStatus(ctx, linkID, sqlite.GroupLinkRejected, nil)
	})
}

// ---------------------------------------------------------------- ThePornDB movie listings

// ThePornDB often adds a movie's scenes months after the movie, so each
// ThePornDB movie in the library has its listing read again once a month.
const tpdbSweepEvery = 30 * 24 * time.Hour

const tpdbSweepBatch = 200

type tpdbSweep struct {
	GroupID int
	Name    string
	TPDBID  string
}

// sweepTPDBMovie links the library's scenes that ThePornDB lists in a
// movie. It returns how many were linked.
func sweepTPDBMovie(ctx context.Context, box *models.StashBox, w tpdbSweep) int {
	r := GetInstance().Repository
	listed := tpdbMovieScenes(ctx, box, w.TPDBID)
	// the movie's missing cover and details
	if d := tpdbMovieDetails(ctx, box, w.TPDBID); d != nil {
		fillGroupFromTPDB(ctx, w.GroupID, *d)
	}
	n := 0
	err := r.WithTxn(ctx, func(ctx context.Context) error {
		defer func() { _ = sqlite.MarkTPDBSweep(ctx, w.GroupID) }()
		if len(listed) == 0 {
			return nil
		}
		var ids []string
		for _, l := range listed {
			ids = append(ids, l.IDs...)
		}
		local, err := sqlite.ScenesByStashIDs(ctx, box.Endpoint, ids)
		if err != nil {
			return err
		}
		key := normalName(w.Name)
		for _, l := range listed {
			sceneID := 0
			for _, id := range l.IDs {
				if sid, ok := local[strings.ToLower(id)]; ok {
					sceneID = sid
					break
				}
			}
			if sceneID == 0 {
				continue
			}
			in, err := sqlite.SceneInGroup(ctx, sceneID, w.GroupID)
			if err != nil {
				return err
			}
			if in {
				continue
			}
			status, err := sqlite.GroupLinkStatus(ctx, sceneID, key)
			if err != nil {
				return err
			}
			// rejected or undone, or taken out of the movie by hand
			if status == sqlite.GroupLinkRejected || status == sqlite.GroupLinkLinked || status == sqlite.GroupLinkApproved {
				continue
			}
			if err := addSceneToGroup(ctx, r, sceneID, w.GroupID, l.Index); err != nil {
				return err
			}
			reason := "ThePornDB lists this scene in the movie."
			gid := w.GroupID
			if status == sqlite.GroupLinkSuggested {
				if err := sqlite.ConfirmSuggestion(ctx, sceneID, key, gid, reason, false); err != nil {
					return err
				}
			} else if err := sqlite.AddGroupLink(ctx, sqlite.SceneGroupLink{
				SceneID: sceneID, GroupID: &gid, GroupName: w.Name, NameKey: key, SceneIndex: l.Index,
				Source: "ThePornDB", Reason: reason, Status: sqlite.GroupLinkLinked,
			}); err != nil {
				return err
			}
			if err := sqlite.MarkGroupCheck(ctx, sceneID, true); err != nil {
				return err
			}
			logger.Infof("[groups] scene %d is part of %q: %s", sceneID, w.Name, reason)
			n++
		}
		return nil
	})
	if err != nil {
		logger.Warnf("[groups] ThePornDB listing of %q: %v", w.Name, err)
	}
	return n
}

// sweepDueTPDBMovies reads the listings of the ThePornDB movies due a look.
func sweepDueTPDBMovies(ctx context.Context) int {
	mgr := GetInstance()
	box := tpdbBox(mgr.Config.GetStashBoxes())
	if box == nil {
		return 0
	}
	var due []sqlite.TPDBMovie
	_ = mgr.Repository.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		due, err = sqlite.GroupsDueTPDBSweep(ctx, time.Now().Add(-tpdbSweepEvery), tpdbSweepBatch)
		return err
	})
	n := 0
	for i, g := range due {
		if job.IsCancelled(ctx) {
			break
		}
		if i > 0 {
			time.Sleep(time.Second)
		}
		id := strings.TrimPrefix(g.URL, "https://theporndb.net/movies/")
		id = strings.SplitN(strings.SplitN(id, "?", 2)[0], "/", 2)[0]
		if id == "" {
			continue
		}
		n += sweepTPDBMovie(ctx, box, tpdbSweep{GroupID: g.GroupID, Name: g.Name, TPDBID: id})
	}
	return n
}
