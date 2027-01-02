package api

// Stasharr: performer supercuts.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/access"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

func supercutKey(ctx context.Context, performerID int) string {
	return fmt.Sprintf("performer-%d-u%d", performerID, sqlite.PlaylistUserID(ctx))
}

// supercutFor picks a performer's moments and loads their scenes.
func (r *Resolver) supercutFor(ctx context.Context, id string, minutes *int) (int, []manager.SupercutClip, error) {
	pid, err := strconv.Atoi(id)
	if err != nil {
		return 0, nil, fmt.Errorf("converting id: %w", err)
	}
	m := 0
	if minutes != nil {
		m = *minutes
	}
	clips, err := manager.PerformerSupercut(ctx, pid, m)
	return pid, clips, err
}

func (r *queryResolver) PerformerSupercut(ctx context.Context, id string, minutes *int) ([]*TVProgramme, error) {
	_, clips, err := r.supercutFor(ctx, id, minutes)
	if err != nil {
		return nil, err
	}
	ret := []*TVProgramme{}
	if len(clips) == 0 {
		return ret, nil
	}
	ids := make([]int, len(clips))
	for i, c := range clips {
		ids[i] = c.SceneID
	}
	scenes := map[int]*models.Scene{}
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		found, err := r.repository.Scene.FindMany(ctx, ids)
		for _, s := range found {
			if s != nil {
				scenes[s.ID] = s
			}
		}
		return err
	}); err != nil {
		return nil, err
	}
	for _, c := range clips {
		s := scenes[c.SceneID]
		if s == nil {
			continue
		}
		p := &TVProgramme{Scene: s, Start: c.Start, End: c.End, FileStart: c.FileStart, FileEnd: c.FileEnd}
		if c.Title != "" {
			t := c.Title
			p.Title = &t
		}
		ret = append(ret, p)
	}
	return ret, nil
}

func (r *mutationResolver) PerformerSupercutVideoStart(ctx context.Context, id string, minutes *int) (string, error) {
	if p := access.FromContext(ctx); !p.CanDownload() {
		return "", errors.New("downloads are not allowed for this account")
	}
	pid, clips, err := r.supercutFor(ctx, id, minutes)
	if err != nil {
		return "", err
	}
	var name string
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		p, err := r.repository.Performer.Find(ctx, pid)
		if p != nil {
			name = p.Name
		}
		return err
	}); err != nil {
		return "", err
	}
	if name == "" {
		return "", fmt.Errorf("performer %d not found", pid)
	}
	jobID, err := manager.StartSupercutVideo(ctx, supercutKey(ctx, pid), name, clips)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(jobID), nil
}

func (r *queryResolver) PerformerSupercutVideo(ctx context.Context, id string) (*SupercutVideoState, error) {
	pid, err := strconv.Atoi(id)
	if err != nil {
		return nil, fmt.Errorf("converting id: %w", err)
	}
	z := manager.SupercutVideoFor(supercutKey(ctx, pid))
	if z == nil {
		return nil, nil
	}
	ret := &SupercutVideoState{Status: z.Status, Done: z.Done, Total: z.Total, Size: float64(z.Size)}
	if z.Error != "" {
		e := z.Error
		ret.Error = &e
	}
	if z.Status == "done" {
		u := fmt.Sprintf("/performer/%d/supercut.mp4", pid)
		ret.URL = &u
	}
	return ret, nil
}

func (rs performerRoutes) Supercut(w http.ResponseWriter, r *http.Request) {
	performer := r.Context().Value(performerKey).(*models.Performer)
	if p := access.FromContext(r.Context()); !p.CanDownload() {
		http.Error(w, "downloads are not allowed for this account", http.StatusForbidden)
		return
	}
	path, name, ok := manager.SupercutVideoPath(supercutKey(r.Context(), performer.ID))
	if !ok {
		http.Error(w, "no supercut video ready: make it first", http.StatusNotFound)
		return
	}
	setDownloadName(w, name)
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeFile(w, r, path)
}
