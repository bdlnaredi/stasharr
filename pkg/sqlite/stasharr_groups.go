package sqlite

// Stasharr: which scenes still need their movie (group) looked up.

import (
	"context"
	"strings"
	"time"
)

// Many scenes are not part of any movie, so a scene where nothing was found
// is looked up less and less often: after a week, a month and three months,
// then twice a year (ThePornDB often adds a scene's movie months later).
// Scenes with a movie are looked up again twice a year, for further movies
// (compilations) they turned up in.
var groupRetryAfter = []time.Duration{7 * 24 * time.Hour, 30 * 24 * time.Hour, 90 * 24 * time.Hour}

const groupFoundRecheck = 180 * 24 * time.Hour

// ScenesNeedingGroups lists the scenes due a look-up, newest first:
// never checked scenes without a movie, scenes not found whose next try is
// due (all of them when again is true; the rest oldest first), and scenes
// linked by Stasharr whose
// twice-yearly look again is due. Scenes given a movie by hand and never
// looked up are left alone.
func ScenesNeedingGroups(ctx context.Context, again bool, limit int) ([]int, error) {
	now := time.Now()
	var ids []int
	err := dbWrapper.Select(ctx, &ids, `
SELECT s.id FROM scenes s
LEFT JOIN scene_group_checks c ON c.scene_id = s.id
WHERE (c.scene_id IS NULL AND NOT EXISTS (SELECT 1 FROM groups_scenes gs WHERE gs.scene_id = s.id))
   OR (c.found = 0 AND (? OR (c.attempts <= 1 AND c.checked_at < ?) OR (c.attempts = 2 AND c.checked_at < ?) OR (c.attempts = 3 AND c.checked_at < ?) OR (c.attempts >= 4 AND c.checked_at < ?)))
   OR (c.found = 1 AND c.checked_at < ?)
ORDER BY c.scene_id IS NOT NULL, c.checked_at, s.created_at DESC
LIMIT ?`, again,
		Timestamp{now.Add(-groupRetryAfter[0])}, Timestamp{now.Add(-groupRetryAfter[1])}, Timestamp{now.Add(-groupRetryAfter[2])},
		Timestamp{now.Add(-groupFoundRecheck)}, Timestamp{now.Add(-groupFoundRecheck)}, limit)
	return ids, err
}

// MarkGroupCheck remembers that a scene was looked up, and counts the
// look-ups that found nothing.
func MarkGroupCheck(ctx context.Context, sceneID int, found bool) error {
	_, err := dbWrapper.Exec(ctx, `INSERT INTO scene_group_checks (scene_id, checked_at, found, attempts) VALUES (?, ?, ?, 1)
ON CONFLICT(scene_id) DO UPDATE SET checked_at = excluded.checked_at, found = excluded.found,
  attempts = CASE WHEN excluded.found THEN 0 ELSE scene_group_checks.attempts + 1 END`, sceneID, Timestamp{time.Now()}, found)
	return err
}

// GroupName is a movie's name, aliases and studio, for matching names to it.
type GroupName struct {
	ID      int    `db:"id"`
	Name    string `db:"name"`
	Aliases string `db:"aliases"`
	Studio  string `db:"studio"`
}

// GroupNames lists every movie's name, aliases and studio.
func GroupNames(ctx context.Context) ([]GroupName, error) {
	var ret []GroupName
	err := dbWrapper.Select(ctx, &ret, `SELECT g.id, g.name, COALESCE(g.aliases, '') AS aliases, COALESCE(st.name, '') AS studio
FROM groups g LEFT JOIN studios st ON st.id = g.studio_id`)
	return ret, err
}

// GroupSharesPerformer tells whether any of the performers is in another
// scene of the movie.
func GroupSharesPerformer(ctx context.Context, groupID int, performerIDs []int) (bool, error) {
	if len(performerIDs) == 0 {
		return false, nil
	}
	q := `SELECT EXISTS (SELECT 1 FROM groups_scenes gs JOIN performers_scenes ps ON ps.scene_id = gs.scene_id
WHERE gs.group_id = ? AND ps.performer_id IN (?` + strings.Repeat(",?", len(performerIDs)-1) + `))`
	args := []interface{}{groupID}
	for _, id := range performerIDs {
		args = append(args, id)
	}
	var ok bool
	err := dbWrapper.Get(ctx, &ok, q, args...)
	return ok, err
}

// ---------------------------------------------------------------- links and suggestions

// Status of a SceneGroupLink.
const (
	GroupLinkLinked    = "linked"    // linked automatically
	GroupLinkSuggested = "suggested" // waiting for review
	GroupLinkApproved  = "approved"  // a suggestion that was approved
	GroupLinkRejected  = "rejected"  // never link or suggest again
)

// SceneGroupLink records why a scene was linked to a movie, or suggested.
type SceneGroupLink struct {
	ID           int       `db:"id"`
	SceneID      int       `db:"scene_id"`
	GroupID      *int      `db:"group_id"`
	GroupName    string    `db:"group_name"`
	NameKey      string    `db:"name_key"`
	SceneIndex   *int      `db:"scene_index"`
	Source       string    `db:"source"`
	Reason       string    `db:"reason"`
	Status       string    `db:"status"`
	CreatedGroup bool      `db:"created_group"`
	Data         *string   `db:"data"`
	CreatedAt    Timestamp `db:"created_at"`
}

const groupLinkCols = "id, scene_id, group_id, group_name, name_key, scene_index, source, reason, status, created_group, data, created_at"

// GroupLinkStatus returns the status of a scene and movie name, or "".
func GroupLinkStatus(ctx context.Context, sceneID int, nameKey string) (string, error) {
	var st []string
	err := dbWrapper.Select(ctx, &st, "SELECT status FROM scene_group_links WHERE scene_id = ? AND name_key = ?", sceneID, nameKey)
	if err != nil || len(st) == 0 {
		return "", err
	}
	return st[0], nil
}

// AddGroupLink records a link or suggestion (keeping an existing one).
func AddGroupLink(ctx context.Context, l SceneGroupLink) error {
	_, err := dbWrapper.Exec(ctx, `INSERT INTO scene_group_links
(scene_id, group_id, group_name, name_key, scene_index, source, reason, status, created_group, data, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(scene_id, name_key) DO NOTHING`,
		l.SceneID, l.GroupID, l.GroupName, l.NameKey, l.SceneIndex, l.Source, l.Reason, l.Status, l.CreatedGroup, l.Data, Timestamp{time.Now()})
	return err
}

// GroupLinks lists links with any of the statuses, newest first.
func GroupLinks(ctx context.Context, statuses []string, page, perPage int) ([]SceneGroupLink, int, error) {
	if len(statuses) == 0 {
		return nil, 0, nil
	}
	in := "status IN (?" + strings.Repeat(",?", len(statuses)-1) + ")"
	var args []interface{}
	for _, s := range statuses {
		args = append(args, s)
	}
	var n int
	if err := dbWrapper.Get(ctx, &n, "SELECT COUNT(*) FROM scene_group_links WHERE "+in, args...); err != nil {
		return nil, 0, err
	}
	var ret []SceneGroupLink
	err := dbWrapper.Select(ctx, &ret, "SELECT "+groupLinkCols+" FROM scene_group_links WHERE "+in+" ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?",
		append(args, perPage, (page-1)*perPage)...)
	return ret, n, err
}

// GroupLink finds one link.
func GroupLink(ctx context.Context, id int) (*SceneGroupLink, error) {
	var ret []SceneGroupLink
	if err := dbWrapper.Select(ctx, &ret, "SELECT "+groupLinkCols+" FROM scene_group_links WHERE id = ?", id); err != nil || len(ret) == 0 {
		return nil, err
	}
	return &ret[0], nil
}

// SetGroupLinkStatus changes a link's status (and its movie, once added).
func SetGroupLinkStatus(ctx context.Context, id int, status string, groupID *int) error {
	_, err := dbWrapper.Exec(ctx, "UPDATE scene_group_links SET status = ?, group_id = COALESCE(?, group_id) WHERE id = ?", status, groupID, id)
	return err
}

// RemoveSceneFromGroup unlinks a scene from a movie.
func RemoveSceneFromGroup(ctx context.Context, sceneID, groupID int) error {
	_, err := dbWrapper.Exec(ctx, "DELETE FROM groups_scenes WHERE scene_id = ? AND group_id = ?", sceneID, groupID)
	return err
}

// GroupSceneCount counts a movie's scenes.
func GroupSceneCount(ctx context.Context, groupID int) (int, error) {
	var n int
	err := dbWrapper.Get(ctx, &n, "SELECT COUNT(*) FROM groups_scenes WHERE group_id = ?", groupID)
	return n, err
}

// FolderSceneCount counts the scenes whose main file is in the same folder
// as this scene's main file.
func FolderSceneCount(ctx context.Context, sceneID int) (int, error) {
	var n int
	err := dbWrapper.Get(ctx, &n, `
SELECT COUNT(DISTINCT sf2.scene_id) FROM scenes_files sf
JOIN files f ON f.id = sf.file_id
JOIN files f2 ON f2.parent_folder_id = f.parent_folder_id
JOIN scenes_files sf2 ON sf2.file_id = f2.id AND sf2."primary" = 1
WHERE sf.scene_id = ? AND sf."primary" = 1`, sceneID)
	return n, err
}

// StudioNames lists every studio's name and aliases.
func StudioNames(ctx context.Context) ([]string, error) {
	var ret []string
	err := dbWrapper.Select(ctx, &ret, "SELECT name FROM studios UNION SELECT alias FROM studio_aliases")
	return ret, err
}

// SetGroupLinkCreated records that Stasharr added the link's movie.
func SetGroupLinkCreated(ctx context.Context, id int) error {
	_, err := dbWrapper.Exec(ctx, "UPDATE scene_group_links SET created_group = 1 WHERE id = ?", id)
	return err
}

// ConfirmSuggestion turns a waiting suggestion into an automatic link, when
// a surer source confirmed it.
func ConfirmSuggestion(ctx context.Context, sceneID int, nameKey string, groupID int, reason string, created bool) error {
	_, err := dbWrapper.Exec(ctx, `UPDATE scene_group_links SET status = ?, group_id = ?, reason = ?, created_group = ?
WHERE scene_id = ? AND name_key = ? AND status = ?`, GroupLinkLinked, groupID, reason, created, sceneID, nameKey, GroupLinkSuggested)
	return err
}

// ---------------------------------------------------------------- ThePornDB movie listings

// TPDBMovie is a movie with its ThePornDB link.
type TPDBMovie struct {
	GroupID int    `db:"group_id"`
	Name    string `db:"name"`
	URL     string `db:"url"`
}

// GroupsDueTPDBSweep lists movies from ThePornDB whose scene listing was
// never read, or last read before `before`.
func GroupsDueTPDBSweep(ctx context.Context, before time.Time, limit int) ([]TPDBMovie, error) {
	var ret []TPDBMovie
	err := dbWrapper.Select(ctx, &ret, `
SELECT u.group_id, g.name, u.url FROM group_urls u
JOIN groups g ON g.id = u.group_id
LEFT JOIN group_tpdb_sweeps w ON w.group_id = u.group_id
WHERE u.url LIKE 'https://theporndb.net/movies/%' AND (w.group_id IS NULL OR w.swept_at < ?)
GROUP BY u.group_id
ORDER BY w.swept_at IS NOT NULL, w.swept_at
LIMIT ?`, Timestamp{before}, limit)
	return ret, err
}

// MarkTPDBSweep remembers that a movie's listing was read.
func MarkTPDBSweep(ctx context.Context, groupID int) error {
	_, err := dbWrapper.Exec(ctx, `INSERT INTO group_tpdb_sweeps (group_id, swept_at) VALUES (?, ?)
ON CONFLICT(group_id) DO UPDATE SET swept_at = excluded.swept_at`, groupID, Timestamp{time.Now()})
	return err
}

// ScenesByStashIDs finds library scenes by their IDs on a stash-box.
func ScenesByStashIDs(ctx context.Context, endpoint string, ids []string) (map[string]int, error) {
	ret := map[string]int{}
	if len(ids) == 0 {
		return ret, nil
	}
	type row struct {
		SceneID int    `db:"scene_id"`
		StashID string `db:"stash_id"`
	}
	var rows []row
	args := []interface{}{strings.TrimRight(strings.ToLower(endpoint), "/")}
	for _, id := range ids {
		args = append(args, strings.ToLower(id))
	}
	err := dbWrapper.Select(ctx, &rows, `SELECT scene_id, stash_id FROM scene_stash_ids
WHERE rtrim(lower(endpoint), '/') = ? AND lower(stash_id) IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, args...)
	for _, r := range rows {
		ret[strings.ToLower(r.StashID)] = r.SceneID
	}
	return ret, err
}

// SceneInGroup tells whether a scene is in a movie.
func SceneInGroup(ctx context.Context, sceneID, groupID int) (bool, error) {
	var ok bool
	err := dbWrapper.Get(ctx, &ok, "SELECT EXISTS (SELECT 1 FROM groups_scenes WHERE scene_id = ? AND group_id = ?)", sceneID, groupID)
	return ok, err
}
