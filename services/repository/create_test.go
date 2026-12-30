// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"os"
	"path/filepath"
	"testing"

	repo_model "gitea.dev/models/repo"
	"gitea.dev/models/unittest"
	user_model "gitea.dev/models/user"
	"gitea.dev/modules/git"
	"gitea.dev/modules/git/gitrepo"
	"gitea.dev/modules/setting"
	"gitea.dev/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateRepositoryDirectly(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())

	// a successful creating repository
	user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	testRepoName := "created-repo"
	t.Run("Success", func(t *testing.T) {
		createdRepo, err := CreateRepositoryDirectly(t.Context(), user2, user2, CreateRepoOptions{
			Name:          testRepoName,
			DefaultBranch: "custom-default",
		}, true)
		assert.NoError(t, err)
		assert.NotNil(t, createdRepo)

		exist, err := git.IsRepositoryExist(t.Context(), gitrepo.CodeRepoByName(user2.Name, createdRepo.Name))
		assert.NoError(t, err)
		assert.True(t, exist)

		branch, err := git.GetDefaultBranch(t.Context(), createdRepo)
		assert.NoError(t, err)
		assert.Equal(t, "custom-default", branch)

		unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerName: user2.Name, Name: createdRepo.Name})

		assert.NoError(t, git.ForceFastImport(t.Context(), createdRepo, []git.FastImportCommand{{
			Ref:   git.BranchPrefix + createdRepo.DefaultBranch,
			Files: []git.FastImportFile{{Path: "existing.txt"}},
		}}))
		tmpDir := t.TempDir()
		assert.NoError(t, prepareRepoCommit(t.Context(), createdRepo, tmpDir, CreateRepoOptions{Readme: "Default"}))
		assert.NoFileExists(t, filepath.Join(tmpDir, "existing.txt"))

		err = DeleteRepositoryDirectly(t.Context(), createdRepo.ID)
		assert.NoError(t, err)
	})

	t.Run("Failure", func(t *testing.T) {
		// a failed creating because some mock data
		// create the repository directory so that the creation will fail after database record created.
		testFailureRepoName := testRepoName
		testFailureRepo := gitrepo.CodeRepoByName(user2.Name, testFailureRepoName)
		testFailurePath := gitrepo.RepoLocalPath(testFailureRepo)
		assert.NoError(t, os.MkdirAll(testFailurePath, os.ModePerm))

		createdRepo2, err := CreateRepositoryDirectly(t.Context(), user2, user2, CreateRepoOptions{
			Name: testFailureRepoName,
		}, true)
		assert.Nil(t, createdRepo2)
		assert.Error(t, err)

		// assert the cleanup is successful
		unittest.AssertNotExistsBean(t, &repo_model.Repository{OwnerName: user2.Name, Name: testFailureRepoName})

		exist, err := git.IsRepositoryExist(t.Context(), testFailureRepo)
		assert.NoError(t, err)
		assert.False(t, exist)
	})
}

func TestCreateRepositoryWatchModePreference(t *testing.T) {
	t.Run("Explicit all overrides instance default off", func(t *testing.T) {
		assert.NoError(t, unittest.PrepareTestDatabase())
		defer test.MockVariableValue(&setting.Service.AutoWatchNewRepos, false)()
		ctx := t.Context()
		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		require.NoError(t, repo_model.SetUserWatchModePreference(ctx, user.ID, repo_model.WatchPreferenceAll))

		repo, err := CreateRepositoryDirectly(ctx, user, user, CreateRepoOptions{Name: "watch-all-repo", IsMirror: true}, true)
		require.NoError(t, err)
		watch, err := repo_model.GetWatch(ctx, user.ID, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, repo_model.WatchModeNormal, watch.Mode)
		assert.True(t, watch.IsWatchingAll())
	})

	t.Run("Participating overrides instance default on", func(t *testing.T) {
		assert.NoError(t, unittest.PrepareTestDatabase())
		defer test.MockVariableValue(&setting.Service.AutoWatchNewRepos, true)()
		ctx := t.Context()
		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		require.NoError(t, repo_model.SetUserWatchModePreference(ctx, user.ID, repo_model.WatchPreferenceParticipate))

		repo, err := CreateRepositoryDirectly(ctx, user, user, CreateRepoOptions{Name: "watch-participate-repo", IsMirror: true}, true)
		require.NoError(t, err)
		unittest.AssertNotExistsBean(t, &repo_model.Watch{UserID: user.ID, RepoID: repo.ID})
	})

	t.Run("No preference follows instance default", func(t *testing.T) {
		assert.NoError(t, unittest.PrepareTestDatabase())
		defer test.MockVariableValue(&setting.Service.AutoWatchNewRepos, true)()
		ctx := t.Context()
		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})

		repo, err := CreateRepositoryDirectly(ctx, user, user, CreateRepoOptions{Name: "watch-default-repo", IsMirror: true}, true)
		require.NoError(t, err)
		watch, err := repo_model.GetWatch(ctx, user.ID, repo.ID)
		require.NoError(t, err)
		assert.Equal(t, repo_model.WatchModeNormal, watch.Mode)
		assert.True(t, watch.IsWatchingAll())
	})
}
