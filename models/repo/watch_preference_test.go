// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo_test

import (
	"testing"

	repo_model "gitea.dev/models/repo"
	"gitea.dev/models/unittest"
	user_model "gitea.dev/models/user"
	"gitea.dev/modules/setting"
	"gitea.dev/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWatchModePreference(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	const (
		userID = 99
		orgID  = int64(3)
	)
	defer test.MockVariableValue(&setting.Service.AutoWatchNewRepos)()
	setting.Service.AutoWatchNewRepos = true

	preference, err := repo_model.GetUserWatchModePreference(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceInherit, preference)

	resolved, err := repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceAll, resolved)

	setting.Service.AutoWatchNewRepos = false
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceParticipate, resolved)

	require.NoError(t, repo_model.SetUserWatchModePreference(ctx, userID, repo_model.WatchPreferenceAll))
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceAll, resolved)

	setting.Service.AutoWatchNewRepos = true
	require.NoError(t, repo_model.SetUserWatchModePreference(ctx, userID, repo_model.WatchPreferenceParticipate))
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceParticipate, resolved)

	require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, userID, orgID, repo_model.WatchPreferenceAll))
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceAll, resolved)

	require.NoError(t, repo_model.SetUserWatchModePreference(ctx, userID, repo_model.WatchPreferenceAll))
	require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, userID, orgID, repo_model.WatchPreferenceParticipate))
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceParticipate, resolved)

	// inheritance at the org level falls back to the personal default
	require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, userID, orgID, repo_model.WatchPreferenceInherit))
	orgPreference, err := repo_model.GetUserOrgWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceInherit, orgPreference)
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceAll, resolved)

	// inheritance at both levels falls back to the instance default
	setting.Service.AutoWatchNewRepos = false
	require.NoError(t, repo_model.SetUserWatchModePreference(ctx, userID, repo_model.WatchPreferenceInherit))
	resolved, err = repo_model.ResolveWatchModePreference(ctx, userID, orgID)
	require.NoError(t, err)
	assert.Equal(t, repo_model.WatchPreferenceParticipate, resolved)

	require.ErrorIs(t, repo_model.SetUserWatchModePreference(ctx, userID, "invalid"), repo_model.ErrInvalidWatchModePreference)
	require.ErrorIs(t, repo_model.SetUserOrgWatchModePreference(ctx, userID, orgID, "invalid"), repo_model.ErrInvalidWatchModePreference)
	assert.False(t, repo_model.IsValidWatchModePreference("invalid"))
	assert.True(t, repo_model.IsValidWatchModePreference(repo_model.WatchPreferenceInherit))
}

func TestWatchModePreferenceBatch(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	const orgID = int64(3)
	defer test.MockVariableValue(&setting.Service.AutoWatchNewRepos, false)()

	require.NoError(t, repo_model.SetUserWatchModePreference(ctx, 2, repo_model.WatchPreferenceParticipate))
	require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, 2, orgID, repo_model.WatchPreferenceAll))
	require.NoError(t, repo_model.SetUserWatchModePreference(ctx, 4, repo_model.WatchPreferenceAll))
	require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, 4, orgID, repo_model.WatchPreferenceParticipate))

	preferences, err := repo_model.ResolveWatchModePreferencesForUsers(ctx, []int64{2, 4, 5}, orgID)
	require.NoError(t, err)
	assert.Equal(t, map[int64]string{
		2: repo_model.WatchPreferenceAll,
		4: repo_model.WatchPreferenceParticipate,
		5: repo_model.WatchPreferenceParticipate,
	}, preferences)

	orgPreferences, err := repo_model.GetUserOrgWatchModePreferences(ctx, 2, []int64{orgID, 6})
	require.NoError(t, err)
	assert.Equal(t, map[int64]string{
		orgID: repo_model.WatchPreferenceAll,
		6:     repo_model.WatchPreferenceInherit,
	}, orgPreferences)
}

func TestWatchRepoForNewAccess(t *testing.T) {
	t.Run("Creates watch when absent", func(t *testing.T) {
		assert.NoError(t, unittest.PrepareTestDatabase())
		ctx := t.Context()
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 3})
		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})

		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: user.ID, RepoID: repo.ID})
		require.NoError(t, repo_model.WatchRepoForNewAccess(ctx, user, repo, false))
		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: user.ID, RepoID: repo.ID})

		require.NoError(t, repo_model.WatchRepoForNewAccess(ctx, user, repo, true))
		watch, err := repo_model.GetWatch(ctx, user.ID, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, repo_model.WatchModeNormal, watch.Mode)
		assert.True(t, watch.IsWatchingAll())
	})

	t.Run("Preserves existing subscriptions", func(t *testing.T) {
		assert.NoError(t, unittest.PrepareTestDatabase())
		ctx := t.Context()
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 3})

		ignoredUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: ignoredUser.ID, RepoID: repo.ID})
		require.NoError(t, repo_model.WatchRepoWithOptions(ctx, ignoredUser, repo, repo_model.WatchOptions{Mode: repo_model.WatchModeDont}))
		require.NoError(t, repo_model.WatchRepoForNewAccess(ctx, ignoredUser, repo, true))
		watch, err := repo_model.GetWatch(ctx, ignoredUser.ID, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, repo_model.WatchModeDont, watch.Mode)

		customUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})
		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: customUser.ID, RepoID: repo.ID})
		require.NoError(t, repo_model.WatchRepoWithOptions(ctx, customUser, repo, repo_model.WatchOptions{
			Mode:        repo_model.WatchModeCustom,
			WatchIssues: true,
		}))
		require.NoError(t, repo_model.WatchRepoForNewAccess(ctx, customUser, repo, true))
		watch, err = repo_model.GetWatch(ctx, customUser.ID, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, repo_model.WatchModeCustom, watch.Mode)
		assert.True(t, watch.IncludeIssues)
		assert.False(t, watch.IncludePullRequests)
		assert.False(t, watch.IncludeReleases)
	})
}
