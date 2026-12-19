package sqlite

// Stasharr: scenes that are parts of a longer file.

import (
	"context"
	"database/sql"
	"errors"
)

// SetScenePart saves where a scene starts and ends in its file, or with nil
// makes it the whole file again.
func SetScenePart(ctx context.Context, sceneID int, start, end *float64) error {
	if (start == nil) != (end == nil) {
		return errors.New("a part needs both a start and an end")
	}
	_, err := dbWrapper.Exec(ctx, "UPDATE scenes SET part_start = ?, part_end = ? WHERE id = ?", start, end, sceneID)
	return err
}

// ScenesSharingFile lists the other scenes linked to a scene's primary file,
// the whole video first, then parts in the order they come in the file.
func ScenesSharingFile(ctx context.Context, sceneID int) ([]int, error) {
	var ids []int
	err := dbWrapper.Select(ctx, &ids, `SELECT DISTINCT o.scene_id
FROM scenes_files p
JOIN scenes_files o ON o.file_id = p.file_id AND o.scene_id <> p.scene_id
JOIN scenes s ON s.id = o.scene_id
WHERE p.scene_id = ? AND p."primary" = 1
ORDER BY s.part_start IS NOT NULL, s.part_start, s.id`, sceneID)
	return ids, err
}

// FileShared tells whether a scene's primary file is also used by another
// scene (it is split into parts, or it is a part).
func FileShared(ctx context.Context, sceneID int) (bool, error) {
	var n int
	err := dbWrapper.Get(ctx, &n, `SELECT COUNT(*) FROM scenes_files p
JOIN scenes_files o ON o.file_id = p.file_id AND o.scene_id <> p.scene_id
WHERE p.scene_id = ? AND p."primary" = 1`, sceneID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return n > 0, err
}
