package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveGroupUsesConfiguredName(t *testing.T) {
	dir := &fakeGroups{byName: map[string]Group{
		"俄罗斯组": {ID: 9, Name: "俄罗斯组", Exclusive: true, Active: true},
	}}
	group, err := ResolveGroup(context.Background(), dir, GroupConfig{Name: "俄罗斯组", NameSet: true})
	require.NoError(t, err)
	require.Equal(t, int64(9), group.ID)
}

func TestResolveGroupProductionDefaultIDOnlyWhenNameMatches(t *testing.T) {
	matched := &fakeGroups{byID: map[int64]Group{
		DefaultGroupID: {ID: DefaultGroupID, Name: DefaultGroupName, Exclusive: true, Active: true},
	}}
	group, err := ResolveGroup(context.Background(), matched, GroupConfig{Name: DefaultGroupName})
	require.NoError(t, err)
	require.Equal(t, DefaultGroupID, group.ID)

	renamed := &fakeGroups{byID: map[int64]Group{
		DefaultGroupID: {ID: DefaultGroupID, Name: "other", Exclusive: true, Active: true},
	}}
	_, err = ResolveGroup(context.Background(), renamed, GroupConfig{Name: DefaultGroupName})
	require.ErrorIs(t, err, errGroupNotFound)
}

func TestResolveGroupExplicitIDAndNameMustMatch(t *testing.T) {
	dir := &fakeGroups{byID: map[int64]Group{
		8: {ID: 8, Name: "俄罗斯组", Exclusive: true, Active: true},
	}}
	group, err := ResolveGroup(context.Background(), dir, GroupConfig{ID: 8, IDSet: true})
	require.NoError(t, err)
	require.Equal(t, int64(8), group.ID)

	_, err = ResolveGroup(context.Background(), dir, GroupConfig{ID: 8, IDSet: true, Name: "other", NameSet: true})
	require.ErrorIs(t, err, errGroupNameMismatch)
}

func TestResolveGroupRejectsPublicGroup(t *testing.T) {
	dir := &fakeGroups{byName: map[string]Group{
		"俄罗斯组": {ID: 3, Name: "俄罗斯组", Exclusive: false, Active: true},
	}}
	_, err := ResolveGroup(context.Background(), dir, GroupConfig{Name: "俄罗斯组", NameSet: true})
	require.ErrorIs(t, err, errGroupUnusable)
	require.False(t, errors.Is(err, errGroupNotFound))
}
