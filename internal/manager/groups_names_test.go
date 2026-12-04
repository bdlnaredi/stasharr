package manager

import "testing"

func TestNameHints(t *testing.T) {
	roots := []string{"/data/porn"}
	studios := map[string]bool{"brazzers exxtra": true, "brazzers": true, "tushy": true}
	cases := []struct {
		info  sceneInfo
		name  string // "" for none
		index int    // 0 for none
		from  string
	}{
		{sceneInfo{Title: "Big Movie 3 - Scene 2", Path: "/data/porn/x/a.mp4", FolderCount: 1}, "Big Movie 3", 2, "title"},
		{sceneInfo{Path: "/data/porn/Big.Movie.3.2019.Scene.02.1080p.WEB-DL.mp4", FolderCount: 40}, "Big Movie 3", 2, "file name"},
		{sceneInfo{Path: "/data/porn/big-movie-3-scene-4.mp4", FolderCount: 1}, "Big Movie 3", 4, "file name"},
		{sceneInfo{Path: "/data/porn/Evil Angel/Anal Hunters Vol. 5 (2019)/clip_a.mp4", FolderCount: 4, Studio: "Evil Angel"}, "Anal Hunters Vol. 5", 0, "folder"},
		{sceneInfo{Path: "/data/porn/Brazzers/brazzers-exxtra-sc1.mp4", FolderCount: 120, Studio: "Brazzers"}, "", 0, ""},
		{sceneInfo{Path: "/data/porn/Riley Reid/riley_reid_hot.mp4", FolderCount: 30, Performers: []string{"Riley Reid"}}, "", 0, ""},
		{sceneInfo{Path: "/data/porn/Downloads/whatever.mp4", FolderCount: 30}, "", 0, ""},
		{sceneInfo{Path: "/data/porn/abc.mp4", FolderCount: 300}, "", 0, ""},
		{sceneInfo{Title: "Hot Summer Fun", Path: "/data/porn/Tushy 2023/x.mp4", FolderCount: 50, Studio: "Tushy"}, "", 0, ""},
		{sceneInfo{Title: "Scene 4", Path: "/data/porn/x/y.mp4", FolderCount: 1}, "", 0, ""},
		{sceneInfo{Title: "The Escort, Scene #3", Path: "/data/porn/x/y.mp4", FolderCount: 1}, "The Escort", 3, "title"},
		{sceneInfo{Path: "/data/porn/[Studio] Pretty Girls Vol 2 - Sc 03 [720p].mkv", FolderCount: 1}, "Pretty Girls Vol 2", 3, "file name"},
	}
	for _, c := range cases {
		c.info.Roots = roots
		c.info.Studios = studios
		hs := nameHints(c.info)
		if c.name == "" {
			if len(hs) > 0 {
				t.Errorf("%s / %q: want nothing, got %q from %s", c.info.Path, c.info.Title, hs[0].Name, hs[0].From)
			}
			continue
		}
		if len(hs) == 0 {
			t.Errorf("%s / %q: want %q, got nothing", c.info.Path, c.info.Title, c.name)
			continue
		}
		h := hs[0]
		idx := 0
		if h.SceneIndex != nil {
			idx = *h.SceneIndex
		}
		if h.Name != c.name || idx != c.index || h.From != c.from {
			t.Errorf("%s / %q: want %q #%d from %s, got %q #%d from %s", c.info.Path, c.info.Title, c.name, c.index, c.from, h.Name, idx, h.From)
		}
	}
}

func TestSimilar(t *testing.T) {
	same := [][2]string{
		{"Anal Hunters Vol. 5", "Anal Hunters Volume 05"},
		{"The Escort", "Escort"},
		{"Pretty Girls & Boys", "Pretty Girls and Boys"},
		{"Neighbor Affair", "Neighbour Affair"},
	}
	for _, p := range same {
		if !similar(p[0], p[1]) {
			t.Errorf("want %q similar to %q", p[0], p[1])
		}
	}
	different := [][2]string{
		{"Big Movie 2", "Big Movie 3"},
		{"Teen Dreams", "Mean Dreams"},
		{"Escort", "Escorts Club"},
	}
	for _, p := range different {
		if similar(p[0], p[1]) {
			t.Errorf("want %q not similar to %q", p[0], p[1])
		}
	}
}
