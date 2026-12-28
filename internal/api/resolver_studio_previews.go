package api

// Stasharr: one ZIP of a studio's generated previews.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/access"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

// previewZipKey tells whose ZIP it is: each account sees only what its tier
// allows, so each gets its own.
func previewZipKey(ctx context.Context, studioID int) string {
	return fmt.Sprintf("studio-%d-u%d", studioID, sqlite.PlaylistUserID(ctx))
}

func (r *mutationResolver) StudioPreviewsZipStart(ctx context.Context, input StudioPreviewsInput) (string, error) {
	if p := access.FromContext(ctx); !p.CanDownload() {
		return "", errors.New("downloads are not allowed for this account")
	}
	studioID, err := strconv.Atoi(input.StudioID)
	if err != nil {
		return "", fmt.Errorf("converting id: %w", err)
	}
	depth := -1
	if input.SubStudios != nil && !*input.SubStudios {
		depth = 0
	}

	var name string
	var scenes []manager.PreviewScene
	hashAlgo := config.GetInstance().GetVideoFileNamingAlgorithm()
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		st, err := r.repository.Studio.Find(ctx, studioID)
		if err != nil {
			return err
		}
		if st == nil {
			return fmt.Errorf("studio %d not found", studioID)
		}
		name = st.Name
		all := -1
		res, err := r.repository.Scene.Query(ctx, models.SceneQueryOptions{
			QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: &all}},
			SceneFilter: &models.SceneFilterType{Studios: &models.HierarchicalMultiCriterionInput{
				Value: []string{input.StudioID}, Modifier: models.CriterionModifierIncludes, Depth: &depth,
			}},
		})
		if err != nil {
			return err
		}
		// FindMany leaves out what the account's tier hides
		for i := 0; i < len(res.IDs); i += 500 {
			batch := res.IDs[i:min(i+500, len(res.IDs))]
			found, err := r.repository.Scene.FindMany(ctx, batch)
			if err != nil {
				return err
			}
			for _, s := range found {
				if s != nil {
					scenes = append(scenes, manager.PreviewScene{ID: s.ID, Title: s.GetTitle(), Hash: s.GetHash(hashAlgo)})
				}
			}
		}
		return nil
	}); err != nil {
		return "", err
	}

	jobID, err := manager.StartPreviewZip(ctx, previewZipKey(ctx, studioID), name, scenes, manager.PreviewKinds{
		Sprites: input.Sprites, Videos: input.Videos, Webps: input.Webps, GIFs: input.Gifs,
	})
	if err != nil {
		return "", err
	}
	return strconv.Itoa(jobID), nil
}

func (r *queryResolver) StudioPreviewsZip(ctx context.Context, studioID string) (*PreviewZipState, error) {
	id, err := strconv.Atoi(studioID)
	if err != nil {
		return nil, fmt.Errorf("converting id: %w", err)
	}
	z := manager.PreviewZipFor(previewZipKey(ctx, id))
	if z == nil {
		return nil, nil
	}
	ret := &PreviewZipState{
		Status: z.Status, Done: z.Done, Total: z.Total, Files: z.Files,
		Missing: z.Missing, Size: float64(z.Size),
	}
	if z.Error != "" {
		e := z.Error
		ret.Error = &e
	}
	if z.Status == "done" {
		u := fmt.Sprintf("/studio/%d/previews.zip", id)
		ret.URL = &u
	}
	return ret, nil
}

func (rs studioRoutes) PreviewsZip(w http.ResponseWriter, r *http.Request) {
	studio := r.Context().Value(studioKey).(*models.Studio)
	if p := access.FromContext(r.Context()); !p.CanDownload() {
		http.Error(w, "downloads are not allowed for this account", http.StatusForbidden)
		return
	}
	path, name, ok := manager.PreviewZipPath(previewZipKey(r.Context(), studio.ID))
	if !ok {
		http.Error(w, "no previews ZIP ready: make it first", http.StatusNotFound)
		return
	}
	setDownloadName(w, name)
	w.Header().Set("Content-Type", "application/zip")
	http.ServeFile(w, r, path)
}
