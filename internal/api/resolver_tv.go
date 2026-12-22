package api

// Stasharr: TV channels.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

func strIDs(list []int) []string {
	ret := make([]string, len(list))
	for i, v := range list {
		ret[i] = strconv.Itoa(v)
	}
	return ret
}

func intIDs(list []string) ([]int, error) {
	ret := make([]int, 0, len(list))
	for _, s := range list {
		v, err := strconv.Atoi(s)
		if err != nil {
			return nil, fmt.Errorf("converting id %q: %w", s, err)
		}
		ret = append(ret, v)
	}
	return ret, nil
}

func tvChannelOut(c manager.TVChannelInfo) *TVChannel {
	return &TVChannel{
		ID:           strconv.Itoa(c.ID),
		Name:         c.Name,
		Kind:         c.Kind,
		TagIds:       strIDs(c.TagIDs),
		PerformerIds: strIDs(c.PerformerIDs),
		StudioIds:    strIDs(c.StudioIDs),
		GroupIds:     strIDs(c.GroupIDs),
		ClipSeconds:  c.ClipSeconds,
		BuiltIn:      c.BuiltIn,
	}
}

// tvNowFor works out what a channel shows now, with its scenes loaded.
func (r *queryResolver) tvNowFor(ctx context.Context, ch manager.TVChannelInfo, upNext int) (*TVNow, error) {
	prog, offset, next, err := manager.TVNow(ctx, ch, upNext)
	if err != nil {
		return nil, err
	}
	all := append([]manager.TVProgramme{prog}, next...)
	sceneIDs := make([]int, 0, len(all))
	for _, p := range all {
		sceneIDs = append(sceneIDs, p.SceneID)
	}
	scenes := map[int]*models.Scene{}
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		found, err := r.repository.Scene.FindMany(ctx, sceneIDs)
		for _, s := range found {
			if s != nil {
				scenes[s.ID] = s
			}
		}
		return err
	}); err != nil {
		return nil, err
	}
	out := func(p manager.TVProgramme) *TVProgramme {
		s := scenes[p.SceneID]
		if s == nil {
			return nil
		}
		ret := &TVProgramme{Scene: s, Start: p.Start, End: p.End, FileStart: p.FileStart, FileEnd: p.FileEnd}
		if p.Title != "" {
			t := p.Title
			ret.Title = &t
		}
		return ret
	}
	now := out(prog)
	if now == nil {
		return nil, manager.ErrTVEmpty
	}
	ret := &TVNow{Channel: tvChannelOut(ch), Programme: now, Offset: offset, Next: []*TVProgramme{}}
	for _, p := range next {
		if o := out(p); o != nil {
			ret.Next = append(ret.Next, o)
		}
	}
	return ret, nil
}

func (r *queryResolver) allTVChannels(ctx context.Context) ([]manager.TVChannelInfo, error) {
	list := manager.BuiltInTVChannels()
	var made []sqlite.TVChannel
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		var err error
		made, err = sqlite.TVChannels(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	// the admins' channels after Everything, before the other built-ins
	ret := []manager.TVChannelInfo{list[0]}
	for _, c := range made {
		ret = append(ret, manager.TVChannelInfo{TVChannel: c})
	}
	return append(ret, list[1:]...), nil
}

func (r *queryResolver) TvGuide(ctx context.Context) ([]*TVNow, error) {
	chans, err := r.allTVChannels(ctx)
	if err != nil {
		return nil, err
	}
	ret := []*TVNow{}
	for _, ch := range chans {
		now, err := r.tvNowFor(ctx, ch, 1)
		if errors.Is(err, manager.ErrTVEmpty) {
			continue
		}
		if err != nil {
			logger.Warnf("[tv] channel %q: %v", ch.Name, err)
			continue
		}
		ret = append(ret, now)
	}
	return ret, nil
}

func (r *queryResolver) TvNow(ctx context.Context, id string, next *int) (*TVNow, error) {
	cid, err := strconv.Atoi(id)
	if err != nil {
		return nil, fmt.Errorf("converting id: %w", err)
	}
	ch, err := manager.TVChannelFor(ctx, cid)
	if err != nil || ch == nil {
		return nil, err
	}
	n := 5
	if next != nil {
		n = max(0, min(*next, 20))
	}
	now, err := r.tvNowFor(ctx, *ch, n)
	if errors.Is(err, manager.ErrTVEmpty) {
		return nil, nil
	}
	return now, err
}

func (r *queryResolver) TvChannels(ctx context.Context) ([]*TVChannel, error) {
	var made []sqlite.TVChannel
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		var err error
		made, err = sqlite.TVChannels(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	ret := []*TVChannel{}
	for _, c := range made {
		ret = append(ret, tvChannelOut(manager.TVChannelInfo{TVChannel: c}))
	}
	return ret, nil
}

func (r *mutationResolver) TvChannelSave(ctx context.Context, input TVChannelInput) (*TVChannel, error) {
	c := sqlite.TVChannel{Name: strings.TrimSpace(input.Name), Kind: input.Kind, ClipSeconds: 45}
	if c.Name == "" {
		return nil, errors.New("give the channel a name")
	}
	if c.Kind != "scenes" && c.Kind != "moments" {
		return nil, errors.New("a channel shows scenes or moments")
	}
	if input.ClipSeconds != nil {
		c.ClipSeconds = max(10, min(*input.ClipSeconds, 600))
	}
	var err error
	if c.TagIDs, err = intIDs(input.TagIds); err != nil {
		return nil, err
	}
	if c.PerformerIDs, err = intIDs(input.PerformerIds); err != nil {
		return nil, err
	}
	if c.StudioIDs, err = intIDs(input.StudioIds); err != nil {
		return nil, err
	}
	if c.GroupIDs, err = intIDs(input.GroupIds); err != nil {
		return nil, err
	}
	if input.ID != nil && *input.ID != "" {
		if c.ID, err = strconv.Atoi(*input.ID); err != nil || c.ID <= 0 {
			return nil, errors.New("built-in channels cannot be changed")
		}
	}
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		if c.ID > 0 {
			old, err := sqlite.TVChannelByID(ctx, c.ID)
			if err != nil {
				return err
			}
			if old == nil {
				return fmt.Errorf("channel %d not found", c.ID)
			}
			c.Position = old.Position
		}
		c.ID, err = sqlite.SaveTVChannel(ctx, c)
		return err
	}); err != nil {
		return nil, err
	}
	manager.ForgetTVSchedules()
	return tvChannelOut(manager.TVChannelInfo{TVChannel: c}), nil
}

func (r *mutationResolver) TvChannelDelete(ctx context.Context, id string) (bool, error) {
	cid, err := strconv.Atoi(id)
	if err != nil || cid <= 0 {
		return false, errors.New("built-in channels cannot be removed")
	}
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		return sqlite.DeleteTVChannel(ctx, cid)
	}); err != nil {
		return false, err
	}
	manager.ForgetTVSchedules()
	return true, nil
}
