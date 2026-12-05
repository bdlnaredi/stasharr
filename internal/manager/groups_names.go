package manager

// Stasharr: finding a scene's movie from names.
//
// When neither ThePornDB nor the scrapers of the scene's own links name the
// movie, the scene's title, file name and folder often do:
//
//	"Big Movie 3 - Scene 2"          title or file name with a scene number
//	"Big.Movie.3.2019.Scene.02.mp4"  release style file name
//	"Big Movie 3 (2019)/clip.mp4"    a folder that holds several scenes
//
// The name found is matched against the movies already in the library, then
// searched with the installed scrapers that can find movies by name
// (AdultEmpire, Hotmovies, Dorcel Vision and others), which give the cover,
// date and studio. When nothing matches, the movie is added with the name
// alone, but only from a scene number or a folder of several scenes.

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scraper"
	"github.com/stashapp/stash/pkg/sqlite"
)

// ---------------------------------------------------------------- names

var (
	// "<movie> - Scene 2", "<movie>.Scene.02", "<movie> Sc 3", "<movie> CD1"
	sceneNumberRe = regexp.MustCompile(`(?i)^(.*?)[\s._\-,:#(\[]*\b(?:scene|scn|sc|cd|disc|disk)[\s._\-#]*0*(\d{1,2})\b`)
	// things in release names that are not part of a title
	releaseJunkRe = regexp.MustCompile(`(?i)\b(?:xxx|\d{3,4}p|4k|uhd|hd|sd|web[\s.-]?dl|webrip|dvdrip|bdrip|bluray|hevc|x26[45]|h26[45]|avc|aac|mp4|split\s?scenes?|repack|proper|internal)\b`)
	yearRe        = regexp.MustCompile(`[\s(\[]*\b(?:19[5-9]\d|20[0-4]\d)\b[)\]]*`)
	bracketsRe    = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}`)
	titleSpacesRe = regexp.MustCompile(`\s+`)
	folderYearRe  = regexp.MustCompile(`[(\[](?:19[5-9]\d|20[0-4]\d)[)\]]`)
	volumeRe      = regexp.MustCompile(`(?i)\b(?:vol(?:ume)?\.?|#)\s*\d+\b`)
)

// folder names that never name a movie
var genericFolders = map[string]bool{
	"videos": true, "video": true, "movies": true, "movie": true, "scenes": true, "scene": true,
	"downloads": true, "download": true, "complete": true, "completed": true, "new folder": true,
	"clips": true, "clip": true, "media": true, "data": true, "stash": true, "porn": true, "xxx": true,
	"adult": true, "library": true, "incoming": true, "sorted": true, "unsorted": true, "misc": true,
}

// cleanTitle turns a release or file name into a plain title.
func cleanTitle(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	// dots or dashes between words: "Big.Movie.3", "big-movie-3"
	if !strings.Contains(s, " ") {
		if strings.Count(s, ".") >= 2 {
			s = strings.ReplaceAll(s, ".", " ")
		} else if strings.Count(s, "-") >= 1 {
			s = strings.ReplaceAll(s, "-", " ")
		}
	}
	s = bracketsRe.ReplaceAllString(s, " ")
	s = releaseJunkRe.ReplaceAllString(s, " ")
	s = yearRe.ReplaceAllString(s, " ")
	s = titleSpacesRe.ReplaceAllString(s, " ")
	s = strings.Trim(s, " -–—,:;.#(")
	// "big movie 3" from a file name reads better as "Big Movie 3"
	if s == strings.ToLower(s) {
		words := strings.Fields(s)
		for i, w := range words {
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			words[i] = string(r)
		}
		s = strings.Join(words, " ")
	}
	return s
}

// normalName is a name reduced for comparing: lower case, letters and
// digits only, "&" as "and", "volume" as "vol", without a leading "the".
func normalName(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "&", " and ")
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	words := strings.Fields(b.String())
	for i, w := range words {
		switch w {
		case "volume":
			words[i] = "vol"
		case "part":
			words[i] = "pt"
		}
	}
	if len(words) > 1 && words[0] == "the" {
		words = words[1:]
	}
	// "vol 02" and "vol 2" are the same
	for i, w := range words {
		if n, err := strconv.Atoi(w); err == nil {
			words[i] = strconv.Itoa(n)
		}
	}
	return strings.Join(words, " ")
}

// similar tells whether two names are the same movie: equal once
// normalised, or nearly so (a typo, or "the"/"and" differences).
func similar(a, b string) bool {
	na, nb := normalName(a), normalName(b)
	if na == "" || nb == "" {
		return false
	}
	if na == nb {
		return true
	}
	// numbers must agree: "Movie 2" is not "Movie 3"
	if digitsOf(na) != digitsOf(nb) {
		return false
	}
	longest := len(na)
	if len(nb) > longest {
		longest = len(nb)
	}
	return longest >= 8 && float64(levenshtein(na, nb)) <= float64(longest)*0.12
}

func digitsOf(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// nameHint is a movie name read from a scene's title, file or folder.
type nameHint struct {
	Name       string
	SceneIndex *int
	// strong: a scene number or a folder of several scenes, so the movie
	// may be added with this name even when no source knows it
	Strong bool
	From   string
}

// sceneInfo is what the name hints are read from.
type sceneInfo struct {
	Title       string
	Path        string
	FolderCount int
	Studio      string
	Performers  []string
	Roots       []string
	// every studio's name, normalised: a site or channel is not a movie
	Studios map[string]bool
}

func fromNumbered(s, from string) *nameHint {
	m := sceneNumberRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	name := cleanTitle(m[1])
	if len([]rune(name)) < 3 || !strings.ContainsFunc(name, unicode.IsLetter) {
		return nil
	}
	n, _ := strconv.Atoi(m[2])
	h := &nameHint{Name: name, Strong: true, From: from}
	if n > 0 {
		h.SceneIndex = &n
	}
	return h
}

// nameHints reads the movie names a scene's title, file and folder suggest,
// best first.
func nameHints(info sceneInfo) []nameHint {
	var ret []nameHint
	if info.Title != "" {
		if h := fromNumbered(info.Title, "title"); h != nil {
			ret = append(ret, *h)
		}
	}
	base := strings.TrimSuffix(filepath.Base(info.Path), filepath.Ext(info.Path))
	if info.Path != "" {
		if h := fromNumbered(base, "file name"); h != nil {
			ret = append(ret, *h)
		}
	}

	// a folder holding several scenes, named like a movie
	dir := filepath.Dir(info.Path)
	folder := filepath.Base(dir)
	if info.Path != "" && info.FolderCount >= 2 && folder != "." && folder != "/" && !isRoot(dir, info.Roots) {
		name := cleanTitle(folder)
		bad := genericFolders[strings.ToLower(name)] || len([]rune(name)) < 3 || !strings.ContainsFunc(name, unicode.IsLetter)
		// a folder named after the studio or a performer is not a movie
		if info.Studio != "" && normalName(name) == normalName(info.Studio) {
			bad = true
		}
		for _, p := range info.Performers {
			if normalName(name) == normalName(p) {
				bad = true
			}
		}
		if !bad {
			// alone, a folder name only adds a movie when it looks like one:
			// numbered scenes in it, "(2019)" or "Vol. 3" in its name
			movieLike := folderYearRe.MatchString(folder) || volumeRe.MatchString(folder)
			h := nameHint{Name: name, From: "folder"}
			// the scene number from the file name, when it has one
			if m := sceneNumberRe.FindStringSubmatch(base); m != nil {
				movieLike = true
				if n, _ := strconv.Atoi(m[2]); n > 0 {
					h.SceneIndex = &n
				}
			}
			h.Strong = movieLike
			ret = append(ret, h)
		}
	}

	// once each, and never a studio's name
	seen := map[string]bool{}
	var out []nameHint
	for _, h := range ret {
		k := normalName(h.Name)
		if k == "" || seen[k] || info.Studios[k] || (info.Studio != "" && k == normalName(info.Studio)) {
			continue
		}
		seen[k] = true
		out = append(out, h)
	}
	return out
}

func isRoot(dir string, roots []string) bool {
	d := filepath.Clean(dir)
	for _, r := range roots {
		if filepath.Clean(r) == d {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- the library's movies

// groupIndex finds movies already in the library by name or alias, and
// knows the studios' names. Several movies can share a name (each studio's
// "Wife Swap"), so a name gives every movie with it.
type groupIndex struct {
	byName  map[string][]groupEntry
	studios map[string]bool
}

type groupEntry struct {
	ID     int
	Studio string // normalised, "" when unknown
}

func loadGroupIndex(ctx context.Context) *groupIndex {
	gi := &groupIndex{byName: map[string][]groupEntry{}, studios: map[string]bool{}}
	r := GetInstance().Repository
	_ = r.WithReadTxn(ctx, func(ctx context.Context) error {
		if names, err := sqlite.StudioNames(ctx); err == nil {
			for _, n := range names {
				if k := normalName(n); k != "" {
					gi.studios[k] = true
				}
			}
		}
		list, err := sqlite.GroupNames(ctx)
		if err != nil {
			return err
		}
		for _, g := range list {
			gi.add(g.ID, g.Name, g.Studio)
			for _, a := range strings.Split(g.Aliases, ",") {
				gi.add(g.ID, a, g.Studio)
			}
		}
		return nil
	})
	return gi
}

func (gi *groupIndex) add(id int, name, studio string) {
	k := normalName(name)
	if k == "" {
		return
	}
	for _, e := range gi.byName[k] {
		if e.ID == id {
			return
		}
	}
	gi.byName[k] = append(gi.byName[k], groupEntry{ID: id, Studio: normalName(studio)})
}

// findAll returns every movie with this name or alias.
func (gi *groupIndex) findAll(name string) []groupEntry {
	return gi.byName[normalName(name)]
}

// match finds the movie a source names: one with the same name whose
// studio agrees (or is unknown on either side). Two movies of the same
// name from different studios are different movies.
func (gi *groupIndex) match(name, studio string) (int, bool) {
	st := normalName(studio)
	var unknown []groupEntry
	for _, e := range gi.findAll(name) {
		if st != "" && e.Studio == st {
			return e.ID, true
		}
		if st == "" || e.Studio == "" {
			unknown = append(unknown, e)
		}
	}
	// only when it is the one movie of that name it could be
	if len(unknown) == 1 {
		return unknown[0].ID, true
	}
	return 0, false
}

// ---------------------------------------------------------------- searching scrapers

// movieSearchScrapers are the installed scrapers that can both search
// scenes by name and read movies: their results are movie pages.
func movieSearchScrapers() []*scraper.Scraper {
	cache := GetInstance().ScraperCache
	if cache == nil {
		return nil
	}
	var ret []*scraper.Scraper
	for _, s := range cache.ListScrapers([]scraper.ScrapeContentType{scraper.ScrapeContentTypeScene}) {
		if s.Group == nil || s.Scene == nil {
			continue
		}
		for _, t := range s.Scene.SupportedScrapes {
			if t == scraper.ScrapeTypeName {
				ret = append(ret, s)
				break
			}
		}
	}
	return ret
}

// scrapedGroupFrom turns what a scraper returned into a found movie.
func scrapedGroupFrom(c scraper.ScrapedContent, source string) *foundGroup {
	var g *models.ScrapedGroup
	switch t := c.(type) {
	case *models.ScrapedGroup:
		g = t
	case models.ScrapedGroup:
		g = &t
	case *models.ScrapedMovie:
		x := t.ScrapedGroup()
		g = &x
	case models.ScrapedMovie:
		x := t.ScrapedGroup()
		g = &x
	}
	if g == nil || g.Name == nil || strings.TrimSpace(*g.Name) == "" {
		return nil
	}
	f := &foundGroup{StoredID: g.StoredID, Name: strings.TrimSpace(*g.Name), Source: source}
	fillFromScraped(f, g)
	return f
}

func fillFromScraped(f *foundGroup, g *models.ScrapedGroup) {
	if f.Date == "" && g.Date != nil {
		f.Date = *g.Date
	}
	if f.Synopsis == "" && g.Synopsis != nil {
		f.Synopsis = *g.Synopsis
	}
	if f.Director == "" && g.Director != nil {
		f.Director = *g.Director
	}
	if f.Studio == "" && g.Studio != nil && g.Studio.Name != "" {
		f.Studio = g.Studio.Name
	}
	if f.FrontImage == "" && g.FrontImage != nil {
		f.FrontImage = *g.FrontImage
	}
	f.URLs = append(f.URLs, g.URLs...)
	if g.URL != nil && *g.URL != "" {
		f.URLs = append(f.URLs, *g.URL)
	}
}

// searchMovie looks a movie name up with the movie scrapers, and returns
// the first result whose title is the same movie, with its cast as listed
// on the movie's page (to check that the scene really is in it).
func searchMovie(ctx context.Context, name string, scrapers []*scraper.Scraper) (*foundGroup, []string) {
	cache := GetInstance().ScraperCache
	if cache == nil {
		return nil, nil
	}
	for _, sc := range scrapers {
		results, err := cache.ScrapeName(ctx, sc.ID, name, scraper.ScrapeContentTypeScene)
		if err != nil {
			logger.Debugf("[groups] searching %s for %q: %v", sc.Name, name, err)
			continue
		}
		for i, res := range results {
			if i >= 10 {
				break
			}
			var s *models.ScrapedScene
			switch t := res.(type) {
			case *models.ScrapedScene:
				s = t
			case models.ScrapedScene:
				s = &t
			}
			if s == nil || s.Title == nil || !similar(cleanTitle(*s.Title), name) {
				continue
			}
			urls := s.URLs
			if s.URL != nil && *s.URL != "" {
				urls = append(urls, *s.URL)
			}
			for _, u := range urls {
				c, err := cache.ScrapeURL(ctx, u, scraper.ScrapeContentTypeGroup)
				if err != nil || c == nil {
					continue
				}
				f := scrapedGroupFrom(c, sc.Name+" search")
				if f == nil {
					continue
				}
				f.URLs = append(f.URLs, u)
				// the movie's page read as a scene lists its cast
				var cast []string
				if sc2, err := cache.ScrapeURL(ctx, u, scraper.ScrapeContentTypeScene); err == nil && sc2 != nil {
					var ms *models.ScrapedScene
					switch t := sc2.(type) {
					case *models.ScrapedScene:
						ms = t
					case models.ScrapedScene:
						ms = &t
					}
					if ms != nil {
						for _, p := range ms.Performers {
							if p != nil && p.Name != nil && *p.Name != "" {
								cast = append(cast, *p.Name)
							}
						}
						if f.Studio == "" && ms.Studio != nil {
							f.Studio = ms.Studio.Name
						}
					}
				}
				return f, cast
			}
		}
	}
	return nil, nil
}

// sharedName returns a name in both lists (compared normalised), or "".
func sharedName(a, b []string) string {
	set := map[string]bool{}
	for _, x := range a {
		if k := normalName(x); k != "" {
			set[k] = true
		}
	}
	for _, y := range b {
		if set[normalName(y)] {
			return y
		}
	}
	return ""
}

// fillGroupDetails reads a movie's own page when a scraper only gave its
// name and link, for its cover, date and studio.
func fillGroupDetails(ctx context.Context, f *foundGroup) {
	if f.FrontImage != "" && f.Date != "" {
		return
	}
	cache := GetInstance().ScraperCache
	if cache == nil {
		return
	}
	for _, u := range f.URLs {
		c, err := cache.ScrapeURL(ctx, u, scraper.ScrapeContentTypeGroup)
		if err != nil || c == nil {
			continue
		}
		if g := scrapedGroupFrom(c, f.Source); g != nil {
			if f.FrontImage == "" {
				f.FrontImage = g.FrontImage
			}
			if f.Date == "" {
				f.Date = g.Date
			}
			if f.Studio == "" {
				f.Studio = g.Studio
			}
			if f.Director == "" {
				f.Director = g.Director
			}
			if f.Synopsis == "" {
				f.Synopsis = g.Synopsis
			}
			return
		}
	}
}
