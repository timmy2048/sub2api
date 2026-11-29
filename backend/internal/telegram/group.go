package telegram

import (
	"context"
	"errors"
)

var (
	errGroupNotFound     = errors.New("group not found")
	errGroupAmbiguous    = errors.New("group name is ambiguous")
	errGroupUnusable     = errors.New("group is not an active exclusive group")
	errGroupNameMismatch = errors.New("group id and name do not match")
)

// Group is the exclusive group assigned to a new bot account.
type Group struct {
	ID        int64
	Name      string
	Exclusive bool
	Active    bool
}

// GroupDirectory looks up groups without widening the shared group repository.
type GroupDirectory interface {
	GroupByID(ctx context.Context, id int64) (Group, error)
	GroupByName(ctx context.Context, name string) (Group, error)
}

// ResolveGroup picks the configured exclusive group.
// The production default is 俄罗斯组. Id 5 is used only when that row still has this name.
func ResolveGroup(ctx context.Context, directory GroupDirectory, cfg GroupConfig) (Group, error) {
	if directory == nil {
		return Group{}, errGroupNotFound
	}
	name := cfg.Name
	if name == "" {
		name = DefaultGroupName
	}
	if cfg.IDSet {
		group, err := directory.GroupByID(ctx, cfg.ID)
		if err != nil {
			return Group{}, err
		}
		if cfg.NameSet && group.Name != cfg.Name {
			return Group{}, errGroupNameMismatch
		}
		return requireExclusiveActive(group)
	}
	group, err := directory.GroupByName(ctx, name)
	if err == nil {
		return requireExclusiveActive(group)
	}
	if errors.Is(err, errGroupNotFound) && !cfg.NameSet {
		fallback, fallbackErr := directory.GroupByID(ctx, DefaultGroupID)
		if fallbackErr == nil && fallback.Name == DefaultGroupName {
			return requireExclusiveActive(fallback)
		}
	}
	if err == nil {
		return Group{}, errGroupNotFound
	}
	return Group{}, err
}

func requireExclusiveActive(group Group) (Group, error) {
	if group.ID <= 0 || !group.Exclusive || !group.Active {
		return Group{}, errGroupUnusable
	}
	return group, nil
}
