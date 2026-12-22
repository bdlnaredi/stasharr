package sqlite

// Stasharr: TV channels.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// TVChannel is a channel an admin made.
type TVChannel struct {
	ID           int
	Name         string
	Kind         string // "scenes" or "moments"
	TagIDs       []int
	PerformerIDs []int
	StudioIDs    []int
	GroupIDs     []int
	ClipSeconds  int
	Position     int
}

type tvChannelRow struct {
	ID           int       `db:"id"`
	Name         string    `db:"name"`
	Kind         string    `db:"kind"`
	TagIDs       string    `db:"tag_ids"`
	PerformerIDs string    `db:"performer_ids"`
	StudioIDs    string    `db:"studio_ids"`
	GroupIDs     string    `db:"group_ids"`
	ClipSeconds  int       `db:"clip_seconds"`
	Position     int       `db:"position"`
	CreatedAt    Timestamp `db:"created_at"`
}

func idsFromJSON(s string) []int {
	var ids []int
	_ = json.Unmarshal([]byte(s), &ids)
	return ids
}

func idsToJSON(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func (r tvChannelRow) channel() TVChannel {
	return TVChannel{
		ID: r.ID, Name: r.Name, Kind: r.Kind,
		TagIDs: idsFromJSON(r.TagIDs), PerformerIDs: idsFromJSON(r.PerformerIDs),
		StudioIDs: idsFromJSON(r.StudioIDs), GroupIDs: idsFromJSON(r.GroupIDs),
		ClipSeconds: r.ClipSeconds, Position: r.Position,
	}
}

const tvColumns = "id, name, kind, tag_ids, performer_ids, studio_ids, group_ids, clip_seconds, position, created_at"

// TVChannels lists the channels admins made, in their order.
func TVChannels(ctx context.Context) ([]TVChannel, error) {
	var rows []tvChannelRow
	if err := dbWrapper.Select(ctx, &rows, "SELECT "+tvColumns+" FROM tv_channels ORDER BY position, id"); err != nil {
		return nil, err
	}
	ret := make([]TVChannel, len(rows))
	for i, r := range rows {
		ret[i] = r.channel()
	}
	return ret, nil
}

// TVChannelByID finds one channel, or nil.
func TVChannelByID(ctx context.Context, id int) (*TVChannel, error) {
	var r tvChannelRow
	err := dbWrapper.Get(ctx, &r, "SELECT "+tvColumns+" FROM tv_channels WHERE id = ?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c := r.channel()
	return &c, nil
}

// SaveTVChannel adds a channel (ID 0) or changes one, and returns its id.
func SaveTVChannel(ctx context.Context, c TVChannel) (int, error) {
	if c.ID == 0 {
		res, err := dbWrapper.Exec(ctx, `INSERT INTO tv_channels (name, kind, tag_ids, performer_ids, studio_ids, group_ids, clip_seconds, position, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM tv_channels), ?)`,
			c.Name, c.Kind, idsToJSON(c.TagIDs), idsToJSON(c.PerformerIDs), idsToJSON(c.StudioIDs), idsToJSON(c.GroupIDs),
			c.ClipSeconds, Timestamp{time.Now()})
		if err != nil {
			return 0, err
		}
		id, err := res.LastInsertId()
		return int(id), err
	}
	_, err := dbWrapper.Exec(ctx, `UPDATE tv_channels SET name = ?, kind = ?, tag_ids = ?, performer_ids = ?, studio_ids = ?, group_ids = ?, clip_seconds = ?, position = ? WHERE id = ?`,
		c.Name, c.Kind, idsToJSON(c.TagIDs), idsToJSON(c.PerformerIDs), idsToJSON(c.StudioIDs), idsToJSON(c.GroupIDs),
		c.ClipSeconds, c.Position, c.ID)
	return c.ID, err
}

// DeleteTVChannel removes a channel.
func DeleteTVChannel(ctx context.Context, id int) error {
	_, err := dbWrapper.Exec(ctx, "DELETE FROM tv_channels WHERE id = ?", id)
	return err
}
