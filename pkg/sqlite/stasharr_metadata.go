package sqlite

// Stasharr: bookkeeping for the metadata sync from ThePornDB and StashDB.

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Kinds of item the metadata sync keeps track of, and their tables.
var metadataSyncTables = map[string]string{
	"scene":     "scenes",
	"performer": "performers",
	"studio":    "studios",
	"tag":       "tags",
}

// MetadataDue lists items of a kind never synced, or last synced before
// `before`, never synced first then oldest. extra narrows them (SQL on the
// item as `x`), eg to scenes that are not organized.
func MetadataDue(ctx context.Context, kind string, before time.Time, limit int, extra string, args ...interface{}) ([]int, error) {
	table, ok := metadataSyncTables[kind]
	if !ok && !strings.HasPrefix(kind, "scene-") {
		return nil, fmt.Errorf("unknown metadata kind %q", kind)
	}
	if !ok {
		table = "scenes"
	}
	where := ""
	if extra != "" {
		where = " AND (" + extra + ")"
	}
	q := `SELECT x.id FROM ` + table + ` x
LEFT JOIN metadata_sync_state m ON m.kind = ? AND m.item_id = x.id
WHERE (m.item_id IS NULL OR m.synced_at < ?)` + where + `
ORDER BY m.synced_at IS NOT NULL, m.synced_at, x.id DESC
LIMIT ?`
	all := []interface{}{kind, Timestamp{before}}
	all = append(all, args...)
	all = append(all, limit)
	var ids []int
	err := dbWrapper.Select(ctx, &ids, q, all...)
	return ids, err
}

// MarkMetadataSynced remembers when items were synced.
func MarkMetadataSynced(ctx context.Context, kind string, ids []int) error {
	now := Timestamp{time.Now()}
	for _, id := range ids {
		if _, err := dbWrapper.Exec(ctx, `INSERT INTO metadata_sync_state (kind, item_id, synced_at) VALUES (?, ?, ?)
ON CONFLICT(kind, item_id) DO UPDATE SET synced_at = excluded.synced_at`, kind, id, now); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- duplicates

// Status of a MetadataDuplicate.
const (
	DuplicateOpen      = "open"
	DuplicateMerged    = "merged"
	DuplicateDismissed = "dismissed"
)

// MetadataDuplicate is two performers, studios or tags linked to the same
// ThePornDB or StashDB entry.
type MetadataDuplicate struct {
	ID        int       `db:"id"`
	Kind      string    `db:"kind"`
	KeepID    int       `db:"keep_id"`
	OtherID   int       `db:"other_id"`
	Endpoint  string    `db:"endpoint"`
	StashID   string    `db:"stash_id"`
	Status    string    `db:"status"`
	CreatedAt Timestamp `db:"created_at"`
}

var duplicateStashTables = map[string][2]string{
	"performer": {"performer_stash_ids", "performer_id"},
	"studio":    {"studio_stash_ids", "studio_id"},
	"tag":       {"tag_stash_ids", "tag_id"},
}

// FindNewDuplicates records every pair of items of a kind linked to the
// same entry of a database (keeping the older one), unless the pair was
// already recorded. It returns how many were new.
func FindNewDuplicates(ctx context.Context, kind string) (int, error) {
	t, ok := duplicateStashTables[kind]
	if !ok {
		return 0, fmt.Errorf("unknown kind %q", kind)
	}
	res, err := dbWrapper.Exec(ctx, `INSERT INTO metadata_duplicates (kind, keep_id, other_id, endpoint, stash_id, status, created_at)
SELECT ?, a.`+t[1]+`, b.`+t[1]+`, a.endpoint, a.stash_id, ?, ?
FROM `+t[0]+` a JOIN `+t[0]+` b
  ON rtrim(lower(a.endpoint), '/') = rtrim(lower(b.endpoint), '/') AND lower(a.stash_id) = lower(b.stash_id) AND a.`+t[1]+` < b.`+t[1]+`
WHERE a.stash_id <> ''
ON CONFLICT(kind, keep_id, other_id) DO NOTHING`, kind, DuplicateOpen, Timestamp{time.Now()})
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// MetadataDuplicates lists duplicates with a status, newest first.
func MetadataDuplicates(ctx context.Context, status string, page, perPage int) ([]MetadataDuplicate, int, error) {
	var n int
	if err := dbWrapper.Get(ctx, &n, "SELECT COUNT(*) FROM metadata_duplicates WHERE status = ?", status); err != nil {
		return nil, 0, err
	}
	var ret []MetadataDuplicate
	err := dbWrapper.Select(ctx, &ret, `SELECT id, kind, keep_id, other_id, endpoint, stash_id, status, created_at
FROM metadata_duplicates WHERE status = ? ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, status, perPage, (page-1)*perPage)
	return ret, n, err
}

// SetMetadataDuplicateStatus marks a duplicate merged or dismissed.
func SetMetadataDuplicateStatus(ctx context.Context, id int, status string) error {
	_, err := dbWrapper.Exec(ctx, "UPDATE metadata_duplicates SET status = ? WHERE id = ?", status, id)
	return err
}

// CloseGoneDuplicates closes duplicates whose items no longer both exist
// (merged or deleted elsewhere).
func CloseGoneDuplicates(ctx context.Context) error {
	for kind, table := range metadataSyncTables {
		if kind == "scene" {
			continue
		}
		if _, err := dbWrapper.Exec(ctx, `UPDATE metadata_duplicates SET status = ?
WHERE kind = ? AND status = ? AND (
  NOT EXISTS (SELECT 1 FROM `+table+` x WHERE x.id = keep_id) OR
  NOT EXISTS (SELECT 1 FROM `+table+` x WHERE x.id = other_id))`, DuplicateMerged, kind, DuplicateOpen); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- markers

// MarkerImported tells whether a ThePornDB marker was already brought in.
func MarkerImported(ctx context.Context, sceneID int, key string) (bool, error) {
	var ok bool
	err := dbWrapper.Get(ctx, &ok, "SELECT EXISTS (SELECT 1 FROM tpdb_marker_imports WHERE scene_id = ? AND marker_key = ?)", sceneID, key)
	return ok, err
}

// MarkMarkerImported remembers that a ThePornDB marker was brought in.
func MarkMarkerImported(ctx context.Context, sceneID int, key string) error {
	_, err := dbWrapper.Exec(ctx, "INSERT INTO tpdb_marker_imports (scene_id, marker_key) VALUES (?, ?) ON CONFLICT DO NOTHING", sceneID, key)
	return err
}
