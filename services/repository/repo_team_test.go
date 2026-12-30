// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"testing"

	"gitea.dev/models/organization"
	repo_model "gitea.dev/models/repo"
	"gitea.dev/models/unittest"
	user_model "gitea.dev/models/user"
	"gitea.dev/modules/setting"
	"gitea.dev/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTeam_AddRepository(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())

	testSuccess := func(teamID, repoID int64) {
		team := unittest.AssertExistsAndLoadBean(t, &organization.Team{ID: teamID})
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: repoID})
		assert.NoError(t, TeamAddRepository(t.Context(), team, repo))
		unittest.AssertExistsAndLoadBean(t, &organization.TeamRepo{TeamID: teamID, RepoID: repoID})
		unittest.CheckConsistencyFor(t, &organization.Team{ID: teamID}, &repo_model.Repository{ID: repoID})
	}
	testSuccess(2, 3)
	testSuccess(2, 5)

	team := unittest.AssertExistsAndLoadBean(t, &organization.Team{ID: 1})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	assert.Error(t, TeamAddRepository(t.Context(), team, repo))
	unittest.CheckConsistencyFor(t, &organization.Team{ID: 1}, &repo_model.Repository{ID: 1})
}

func TestTeamAddRepositoryWatchModePreference(t *testing.T) {
	t.Run("Organization override takes precedence", func(t *testing.T) {
		assert.NoError(t, unittest.PrepareTestDatabase())
		defer test.MockVariableValue(&setting.Service.AutoWatchNewRepos, false)()
		ctx := t.Context()
		team := unittest.AssertExistsAndLoadBean(t, &organization.Team{ID: 2})
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 5})
		overrideUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		personalUser := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})

		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: overrideUser.ID, RepoID: repo.ID})
		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: personalUser.ID, RepoID: repo.ID})
		require.NoError(t, repo_model.SetUserWatchModePreference(ctx, overrideUser.ID, repo_model.WatchPreferenceParticipate))
		require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, overrideUser.ID, team.OrgID, repo_model.WatchPreferenceAll))
		require.NoError(t, repo_model.SetUserWatchModePreference(ctx, personalUser.ID, repo_model.WatchPreferenceAll))
		require.NoError(t, repo_model.SetUserOrgWatchModePreference(ctx, personalUser.ID, team.OrgID, repo_model.WatchPreferenceParticipate))

		require.NoError(t, TeamAddRepository(ctx, team, repo))

		watch, err := repo_model.GetWatch(ctx, overrideUser.ID, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, repo_model.WatchModeNormal, watch.Mode)
		assert.True(t, watch.IsWatchingAll())
		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: personalUser.ID, RepoID: repo.ID})
	})
}
