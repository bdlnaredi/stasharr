package sqlite

// Stasharr: which scenes still need their movie (group) looked up.

import (
	"context"
	"time"
)

// ScenesNeedingGroups lists scenes that are in no group and were never
// checked, or were checked before `before` without finding one. Matched
// scenes (with a stash ID or a URL) come first, newest first.
func ScenesNeedingGroups(ctx context.Context, before time.Time, limit int) ([]int, error) {
	var ids []int
	err := dbWrapper.Select(ctx, &ids, `
SELECT s.id FROM scenes s
LEFT JOIN scene_group_checks c ON c.scene_id = s.id
WHERE NOT EXISTS (SELECT 1 FROM groups_scenes gs WHERE gs.scene_id = s.id)
  AND (c.scene_id IS NULL OR (c.found = 0 AND c.checked_at < ?))
  AND (EXISTS (SELECT 1 FROM scene_stash_ids si WHERE si.scene_id = s.id)
       OR EXISTS (SELECT 1 FROM scene_urls su WHERE su.scene_id = s.id))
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
