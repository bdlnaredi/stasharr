package api

// Stasharr: several scenes inside one file.

import (
	"context"
	"fmt"
	"strconv"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

func (r *sceneResolver) Part(ctx context.Context, obj *models.Scene) (*ScenePart, error) {
	start, length, ok := obj.PartWindow()
	if !ok {
		return nil, nil
	}
	return &ScenePart{Start: start, End: start + length}, nil
}

func (r *sceneResolver) FileScenes(ctx context.Context, obj *models.Scene) (ret []*models.Scene, err error) {
	err = r.withReadTxn(ctx, func(ctx context.Context) error {
		ids, err := sqlite.ScenesSharingFile(ctx, obj.ID)
		if err != nil || len(ids) == 0 {
			return err
		}
		// only scenes the account may see
		found, err := r.repository.Scene.FindMany(ctx, ids)
		if err != nil {
			return err
		}
		for _, s := range found {
			if s != nil {
				ret = append(ret, s)
			}
		}
		return nil
	})
	if ret == nil {
		ret = []*models.Scene{}
	}
	return ret, err
}

// visibleScene checks the account can see a scene before changing it.
func (r *mutationResolver) visibleScene(ctx context.Context, id string) (int, error) {
	sceneID, err := strconv.Atoi(id)
	if err != nil {
		return 0, fmt.Errorf("converting id: %w", err)
	}
	var s *models.Scene
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		s, err = r.repository.Scene.Find(ctx, sceneID)
		return err
	}); err != nil {
		return 0, err
	}
	if s == nil {
		return 0, fmt.Errorf("scene %d not found", sceneID)
	}
	return sceneID, nil
}

func (r *mutationResolver) SceneSplit(ctx context.Context, input SceneSplitInput) ([]string, error) {
	sceneID, err := r.visibleScene(ctx, input.SceneID)
	if err != nil {
		return nil, err
	}
	parts := make([]manager.ScenePartSpec, 0, len(input.Parts))
	for _, p := range input.Parts {
		if p == nil {
			continue
		}
		spec := manager.ScenePartSpec{Start: p.Start, End: p.End}
		if p.Title != nil {
			spec.Title = *p.Title
		}
		parts = append(parts, spec)
	}
	opts := manager.SplitOptions{CopyMetadata: true, CopyMarkers: true}
	if input.CopyMetadata != nil {
		opts.CopyMetadata = *input.CopyMetadata
	}
	if input.CopyMarkers != nil {
		opts.CopyMarkers = *input.CopyMarkers
	}
	ids, err := manager.SplitScene(ctx, sceneID, parts, opts)
	if err != nil {
		return nil, err
	}
	ret := make([]string, len(ids))
	for i, id := range ids {
		ret[i] = strconv.Itoa(id)
	}
	return ret, nil
}

func (r *mutationResolver) SceneSetPart(ctx context.Context, id string, start *float64, end *float64) (*models.Scene, error) {
	sceneID, err := r.visibleScene(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := manager.SetScenePart(ctx, sceneID, start, end); err != nil {
		return nil, err
	}
	var s *models.Scene
	err = r.withReadTxn(ctx, func(ctx context.Context) error {
		s, err = r.repository.Scene.Find(ctx, sceneID)
		return err
	})
	return s, err
}

func (r *mutationResolver) SceneFindParts(ctx context.Context, id string) (string, error) {
	sceneID, err := r.visibleScene(ctx, id)
	if err != nil {
		return "", err
	}
	jobID, err := manager.StartFindParts(ctx, sceneID)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(jobID), nil
}

func (r *queryResolver) ScenePartSuggestions(ctx context.Context, id string) (*ScenePartFinding, error) {
	sceneID, err := strconv.Atoi(id)
	if err != nil {
		return nil, fmt.Errorf("converting id: %w", err)
	}
	f := manager.PartFindingFor(sceneID)
	if f == nil {
		return nil, nil
	}
	ret := &ScenePartFinding{Status: f.Status, Progress: f.Progress, Parts: []*ScenePartSuggestion{}}
	if f.Error != "" {
		e := f.Error
		ret.Error = &e
	}
	for _, p := range f.Parts {
		ret.Parts = append(ret.Parts, &ScenePartSuggestion{Start: p.Start, End: p.End, Sure: p.Sure})
	}
	return ret, nil
}
