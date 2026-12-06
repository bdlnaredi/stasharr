package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/access"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
	"github.com/stashapp/stash/pkg/sqlite"
)

func (r *Resolver) Reel() ReelResolver { return &reelResolver{r} }

type reelResolver struct{ *Resolver }

var errReelsNotAllowed = errors.New("your tier does not include reels")

func (r *reelResolver) Scene(ctx context.Context, obj *models.Reel) (*models.Scene, error) {
	return loadSceneByID(ctx, obj.SceneID)
}

func loadSceneByID(ctx context.Context, id int) (*models.Scene, error) {
	s, err := loadersSceneByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, access.ErrHidden
	}
	return s, nil
}

func (r *reelResolver) Cover(ctx context.Context, obj *models.Reel) (string, error) {
	baseURL, _ := ctx.Value(BaseURLCtxKey).(string)
	return fmt.Sprintf("%s/reel/%d/cover.jpg?t=%d", baseURL, obj.ID, obj.CreatedAt.Unix()), nil
}

func (r *reelResolver) Stream(ctx context.Context, obj *models.Reel) (string, error) {
	baseURL, _ := ctx.Value(BaseURLCtxKey).(string)
	return fmt.Sprintf("%s/reel/%d/stream.mp4?t=%d", baseURL, obj.ID, obj.CreatedAt.Unix()), nil
}

func (r *sceneResolver) Reels(ctx context.Context, obj *models.Scene) (ret []*models.Reel, err error) {
	if !access.FromContext(ctx).CanViewReels() {
		return []*models.Reel{}, nil
	}
	err = r.withReadTxn(ctx, func(ctx context.Context) error {
		ret, err = r.repository.Reel.FindBySceneID(ctx, obj.ID)
		return err
	})
	if ret == nil {
		ret = []*models.Reel{}
	}
	return ret, err
}

func (r *queryResolver) FindReels(ctx context.Context, page *int, perPage *int, seed *int, startID *string) (*FindReelsResultType, error) {
	if !access.FromContext(ctx).CanViewReels() {
		return nil, errReelsNotAllowed
	}
	p, pp := 1, 40
	if page != nil {
		p = *page
	}
	if perPage != nil {
		pp = *perPage
	}
	if pp > 200 {
		pp = 200
	}
	ret := &FindReelsResultType{}
	err := r.withReadTxn(ctx, func(ctx context.Context) error {
		s, first := 0, 0
		if seed != nil {
			s = *seed
		}
		if startID != nil && *startID != "" {
			first, _ = strconv.Atoi(*startID)
		}
		reels, count, err := r.repository.Reel.Query(ctx, p, pp, s, first)
		if err != nil {
			return err
		}
		ret.Reels = reels
		ret.Count = count
		return nil
	})
	if ret.Reels == nil {
		ret.Reels = []*models.Reel{}
	}
	return ret, err
}

func (r *mutationResolver) GenerateReels(ctx context.Context, input GenerateReelsInput) (string, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return "", err
	}
	if !config.GetInstance().GetReelsEnabled() {
		return "", errors.New("reels are switched off (Settings → Auto-import → Reels)")
	}
	ids, err := stringslice.StringSliceToIntSlice(input.SceneIds)
	if err != nil {
		return "", err
	}
	j := &manager.ReelJob{SceneIDs: ids}
	if input.Duration != nil {
		if *input.Duration < 5 || *input.Duration > 90 {
			return "", errors.New("reel length must be between 5 and 90 seconds")
		}
		j.Duration = *input.Duration
	}
	if input.Count != nil {
		if *input.Count < 1 || *input.Count > 5 {
			return "", errors.New("reels per scene must be between 1 and 5")
		}
		j.Count = *input.Count
	}
	if input.Overwrite != nil {
		j.Overwrite = *input.Overwrite
	}
	// jobs run without the requesting user, so they see the whole library
	jobID := manager.GetInstance().JobManager.Add(context.WithoutCancel(access.WithPrincipal(ctx, nil)), "Making reels...", j)
	return strconv.Itoa(jobID), nil
}

func (r *mutationResolver) ReelDestroy(ctx context.Context, id string) (bool, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return false, err
	}
	rid, err := strconv.Atoi(id)
	if err != nil {
		return false, fmt.Errorf("invalid id %q", id)
	}
	var reel *models.Reel
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		reel, err = r.repository.Reel.Find(ctx, rid)
		if err != nil {
			return err
		}
		if reel == nil {
			return fmt.Errorf("reel %d not found", rid)
		}
		return r.repository.Reel.Destroy(ctx, rid)
	}); err != nil {
		return false, err
	}
	_ = os.Remove(reel.Path)
	_ = os.Remove(manager.ReelCoverPath(reel.Path))
	return true, nil
}

func watcherConfig() *LibraryWatcherConfig {
	mgr := manager.GetInstance()
	cfg := mgr.Config
	ret := &LibraryWatcherConfig{
		Enabled:             cfg.GetWatcherEnabled(),
		DebounceSeconds:     cfg.GetWatcherDebounceSeconds(),
		Identify:            cfg.GetWatcherIdentify(),
		FindGroups:          cfg.GetWatcherFindGroups(),
		FindGroupsFromNames: cfg.GetGroupsFromNames(),
		MetadataSync:        cfg.GetMetadataSync(),
		GenerateReels:       cfg.GetWatcherGenerateReels(),
		GenerateMedia:       cfg.GetWatcherGenerateMedia(),
		CreateMissing:       cfg.GetWatcherCreateMissing(),
		AudioEnabled:        cfg.GetAudioEnabled(),
		AudioExtensions:     cfg.GetAudioExtensions(),
		PollMinutes:         cfg.GetWatcherPollMinutes(),
		ReelDuration:        cfg.GetReelDuration(),
		ReelCount:           cfg.GetReelCount(),
		ReelsEnabled:        cfg.GetReelsEnabled(),
		ReelsAi:             cfg.GetReelsAI(),
		IdentifySources:     manager.IdentifySourceNames(cfg),
		WatchedPaths:        []string{},
	}
	if ret.IdentifySources == nil {
		ret.IdentifySources = []string{}
	}
	if mgr.Watcher != nil {
		ret.Running = mgr.Watcher.Running()
		if ret.Running {
			ret.WatchedPaths = mgr.Watcher.WatchedPaths()
		}
		if at, result := mgr.Watcher.Status(); !at.IsZero() {
			ret.LastCheckAt = &at
			ret.LastResult = &result
		}
	}
	return ret
}

func (r *queryResolver) LibraryWatcherConfig(ctx context.Context) (*LibraryWatcherConfig, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return nil, err
	}
	return watcherConfig(), nil
}

func (r *mutationResolver) ConfigureLibraryWatcher(ctx context.Context, input LibraryWatcherConfigInput) (*LibraryWatcherConfig, error) {
	if err := access.RequireRole(ctx, access.RoleAdmin); err != nil {
		return nil, err
	}
	mgr := manager.GetInstance()
	cfg := mgr.Config

	if input.Enabled != nil {
		cfg.SetBool(config.WatcherEnabled, *input.Enabled)
	}
	if input.DebounceSeconds != nil {
		if *input.DebounceSeconds < 5 || *input.DebounceSeconds > 3600 {
			return nil, errors.New("wait time must be between 5 and 3600 seconds")
		}
		cfg.SetInt(config.WatcherDebounceSeconds, *input.DebounceSeconds)
	}
	if input.Identify != nil {
		cfg.SetBool(config.WatcherIdentify, *input.Identify)
	}
	if input.FindGroups != nil {
		cfg.SetBool(config.WatcherFindGroups, *input.FindGroups)
	}
	if input.FindGroupsFromNames != nil {
		cfg.SetBool(config.GroupsFromNames, *input.FindGroupsFromNames)
	}
	if input.MetadataSync != nil {
		cfg.SetBool(config.MetadataSync, *input.MetadataSync)
	}
	if input.ReelsEnabled != nil {
		cfg.SetBool(config.ReelsEnabled, *input.ReelsEnabled)
	}
	if input.ReelsAi != nil {
		cfg.SetBool(config.ReelsAI, *input.ReelsAi)
	}
	if input.GenerateReels != nil {
		cfg.SetBool(config.WatcherGenerateReels, *input.GenerateReels)
	}
	if input.GenerateMedia != nil {
		cfg.SetBool(config.WatcherGenerateMedia, *input.GenerateMedia)
	}
	if input.CreateMissing != nil {
		cfg.SetBool(config.WatcherCreateMissing, *input.CreateMissing)
	}
	if input.AudioEnabled != nil {
		cfg.SetBool(config.AudioEnabled, *input.AudioEnabled)
	}
	if input.AudioExtensions != nil {
		var exts []string
		for _, e := range input.AudioExtensions {
			e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
			if e == "" {
				continue
			}
			if slices.Contains(cfg.GetVideoExtensions(), e) {
				return nil, fmt.Errorf("%s is already a video extension", e)
			}
			exts = append(exts, e)
		}
		if len(exts) == 0 {
			exts = config.DefaultAudioExtensions
		}
		cfg.SetInterface(config.AudioExtensions, exts)
	}
	if input.PollMinutes != nil {
		if *input.PollMinutes < 0 || *input.PollMinutes > 1440 {
			return nil, errors.New("poll interval must be between 0 and 1440 minutes")
		}
		cfg.SetInt(config.WatcherPollMinutes, *input.PollMinutes)
	}
	if input.ReelDuration != nil {
		if *input.ReelDuration < 5 || *input.ReelDuration > 90 {
			return nil, errors.New("reel length must be between 5 and 90 seconds")
		}
		cfg.SetFloat(config.ReelDuration, *input.ReelDuration)
	}
	if input.ReelCount != nil {
		if *input.ReelCount < 1 || *input.ReelCount > 5 {
			return nil, errors.New("reels per scene must be between 1 and 5")
		}
		cfg.SetInt(config.ReelCount, *input.ReelCount)
	}
	if err := cfg.Write(); err != nil {
		return nil, err
	}

	if mgr.Watcher != nil {
		mgr.Watcher.Restart()
	}
	return watcherConfig(), nil
}

func (r *mutationResolver) LibraryWatcherCheckNow(ctx context.Context) (bool, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return false, err
	}
	w := manager.GetInstance().Watcher
	if w == nil {
		return false, errors.New("auto-import is not available")
	}
	if err := w.CheckNow(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *mutationResolver) LibraryWatcherReidentify(ctx context.Context) (string, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return "", err
	}
	j := job.MakeJobExec(manager.ReidentifyIncomplete)
	jobID := manager.GetInstance().JobManager.Add(context.WithoutCancel(access.WithPrincipal(ctx, nil)), "Auto-import: identify incomplete scenes", j)
	return strconv.Itoa(jobID), nil
}

func (r *mutationResolver) FindSceneGroups(ctx context.Context, again *bool) (string, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return "", err
	}
	jobID := manager.GetInstance().StartGroupBackfill(context.WithoutCancel(access.WithPrincipal(ctx, nil)), again != nil && *again)
	return strconv.Itoa(jobID), nil
}

func (r *queryResolver) MovieLinks(ctx context.Context, status string, page *int, perPage *int) (*MovieLinksResult, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return nil, err
	}
	statuses := []string{status}
	if status == sqlite.GroupLinkLinked {
		statuses = append(statuses, sqlite.GroupLinkApproved)
	}
	p, per := 1, 25
	if page != nil && *page > 0 {
		p = *page
	}
	if perPage != nil && *perPage > 0 && *perPage <= 200 {
		per = *perPage
	}
	ret := &MovieLinksResult{Links: []*MovieLink{}}
	err := r.withReadTxn(ctx, func(ctx context.Context) error {
		list, n, err := sqlite.GroupLinks(ctx, statuses, p, per)
		if err != nil {
			return err
		}
		ret.Count = n
		var sceneIDs, groupIDs []int
		for _, l := range list {
			sceneIDs = append(sceneIDs, l.SceneID)
			if l.GroupID != nil {
				groupIDs = append(groupIDs, *l.GroupID)
			}
		}
		scenes := map[int]*models.Scene{}
		if len(sceneIDs) > 0 {
			found, err := r.repository.Scene.FindMany(ctx, sceneIDs)
			if err != nil {
				return err
			}
			for _, s := range found {
				if s != nil {
					scenes[s.ID] = s
				}
			}
		}
		groups := map[int]*models.Group{}
		if len(groupIDs) > 0 {
			found, err := r.repository.Group.FindMany(ctx, groupIDs)
			if err != nil {
				return err
			}
			for _, g := range found {
				if g != nil {
					groups[g.ID] = g
				}
			}
		}
		for _, l := range list {
			ml := &MovieLink{
				ID:         strconv.Itoa(l.ID),
				Scene:      scenes[l.SceneID],
				GroupName:  l.GroupName,
				SceneIndex: l.SceneIndex,
				Source:     l.Source,
				Reason:     l.Reason,
				Status:     l.Status,
				CreatedAt:  l.CreatedAt.Timestamp,
			}
			if l.GroupID != nil {
				ml.Group = groups[*l.GroupID]
			}
			ret.Links = append(ret.Links, ml)
		}
		return nil
	})
	return ret, err
}

func (r *mutationResolver) ReviewMovieLink(ctx context.Context, id string, approve bool) (bool, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return false, err
	}
	n, err := strconv.Atoi(id)
	if err != nil {
		return false, err
	}
	if err := manager.ReviewGroupLink(ctx, n, approve); err != nil {
		return false, err
	}
	return true, nil
}

func (r *mutationResolver) UndoMovieLink(ctx context.Context, id string) (bool, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return false, err
	}
	n, err := strconv.Atoi(id)
	if err != nil {
		return false, err
	}
	if err := manager.UndoGroupLink(ctx, n); err != nil {
		return false, err
	}
	return true, nil
}

func (r *mutationResolver) SyncMetadata(ctx context.Context, all *bool) (string, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return "", err
	}
	jobID := manager.GetInstance().StartMetadataSync(context.WithoutCancel(access.WithPrincipal(ctx, nil)), all != nil && *all)
	return strconv.Itoa(jobID), nil
}

func (r *mutationResolver) ResolveMetadataDuplicate(ctx context.Context, id string, merged bool) (bool, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return false, err
	}
	n, err := strconv.Atoi(id)
	if err != nil {
		return false, err
	}
	status := sqlite.DuplicateDismissed
	if merged {
		status = sqlite.DuplicateMerged
	}
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		return sqlite.SetMetadataDuplicateStatus(ctx, n, status)
	}); err != nil {
		return false, err
	}
	return true, nil
}

func (r *queryResolver) MetadataDuplicates(ctx context.Context, page *int, perPage *int) (*MetadataDuplicatesResult, error) {
	if err := access.RequireRole(ctx, access.RoleEditor); err != nil {
		return nil, err
	}
	p, per := 1, 25
	if page != nil && *page > 0 {
		p = *page
	}
	if perPage != nil && *perPage > 0 && *perPage <= 200 {
		per = *perPage
	}
	boxes := manager.GetInstance().Config.GetStashBoxes()
	database := func(endpoint string) string {
		for _, b := range boxes {
			if strings.EqualFold(strings.TrimRight(b.Endpoint, "/"), strings.TrimRight(endpoint, "/")) && b.Name != "" {
				return b.Name
			}
		}
		return endpoint
	}
	ret := &MetadataDuplicatesResult{Duplicates: []*MetadataDuplicate{}}
	// (closes duplicates merged or deleted elsewhere, so it writes)
	err := r.withTxn(ctx, func(ctx context.Context) error {
		if err := sqlite.CloseGoneDuplicates(ctx); err != nil {
			return err
		}
		list, n, err := sqlite.MetadataDuplicates(ctx, sqlite.DuplicateOpen, p, per)
		if err != nil {
			return err
		}
		ret.Count = n
		item := func(kind string, id int) (*MetadataDuplicateItem, error) {
			it := &MetadataDuplicateItem{ID: strconv.Itoa(id)}
			switch kind {
			case "performer":
				x, err := r.repository.Performer.Find(ctx, id)
				if err != nil || x == nil {
					return nil, err
				}
				it.Name = x.Name
				if x.Disambiguation != "" {
					d := x.Disambiguation
					it.Detail = &d
				}
			case "studio":
				x, err := r.repository.Studio.Find(ctx, id)
				if err != nil || x == nil {
					return nil, err
				}
				it.Name = x.Name
				if x.ParentID != nil {
					if parent, err := r.repository.Studio.Find(ctx, *x.ParentID); err == nil && parent != nil {
						d := "part of " + parent.Name
						it.Detail = &d
					}
				}
			case "tag":
				x, err := r.repository.Tag.Find(ctx, id)
				if err != nil || x == nil {
					return nil, err
				}
				it.Name = x.Name
			}
			return it, nil
		}
		for _, d := range list {
			keep, err := item(d.Kind, d.KeepID)
			if err != nil {
				return err
			}
			other, err := item(d.Kind, d.OtherID)
			if err != nil {
				return err
			}
			if keep == nil || other == nil {
				continue
			}
			ret.Duplicates = append(ret.Duplicates, &MetadataDuplicate{
				ID:        strconv.Itoa(d.ID),
				Kind:      d.Kind,
				Database:  database(d.Endpoint),
				Keep:      keep,
				Other:     other,
				CreatedAt: d.CreatedAt.Timestamp,
			})
		}
		return nil
	})
	return ret, err
}
