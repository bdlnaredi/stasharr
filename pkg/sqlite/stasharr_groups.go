package sqlite

// Stasharr: which scenes still need their movie (group) looked up.

import (
	"context"
	"time"
)

// ScenesNeedingGroups lists scenes that are in no group and were never
// checked, or were checked before `before` without finding one, newest
// first. Scenes without a stash ID or URL are included: their title, file
// and folder names can still name the movie.
func ScenesNeedingGroups(ctx context.Context, before time.Time, limit int) ([]int, error) {
	var ids []int
	err := dbWrapper.Select(ctx, &ids, `
SELECT s.id FROM scenes s
LEFT JOIN scene_group_checks c ON c.scene_id = s.id
WHERE NOT EXISTS (SELECT 1 FROM groups_scenes gs WHERE gs.scene_id = s.id)
  AND (c.scene_id IS NULL OR (c.found = 0 AND c.checked_at < ?))
ORDER BY s.created_at DESC
LIMIT ?`, Timestamp{before}, limit)
	return ids, err
}

// MarkGroupCheck remembers that a scene was looked up.
func MarkGroupCheck(ctx context.Context, sceneID int, found bool) error {
	_, err := dbWrapper.Exec(ctx, `INSERT INTO scene_group_checks (scene_id, checked_at, found) VALUES (?, ?, ?)
ON CONFLICT(scene_id) DO UPDATE SET checked_at = excluded.checked_at, found = excluded.found`, sceneID, Timestamp{time.Now()}, found)
	return err
}

// GroupName is a movie's name and aliases, for matching names to it.
type GroupName struct {
	ID      int    `db:"id"`
	Name    string `db:"name"`
	Aliases string `db:"aliases"`
}

// GroupNames lists every movie's name and aliases.
func GroupNames(ctx context.Context) ([]GroupName, error) {
	var ret []GroupName
	err := dbWrapper.Select(ctx, &ret, "SELECT id, name, COALESCE(aliases, '') AS aliases FROM groups")
	return ret, err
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
