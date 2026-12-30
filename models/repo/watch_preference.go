// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"gitea.dev/models/db"
	user_model "gitea.dev/models/user"
	"gitea.dev/modules/setting"
	"gitea.dev/modules/util"
)

const (
	WatchPreferenceInherit     = "inherit"
	WatchPreferenceParticipate = "participate"
	WatchPreferenceAll         = "all"
)

var ErrInvalidWatchModePreference = errors.New("invalid watch mode preference")

func orgWatchModeSettingKey(orgID int64) string {
	return user_model.SettingsKeyWatchModeOrgPrefix + strconv.FormatInt(orgID, 10)
}

func IsValidWatchModePreference(preference string) bool {
	return preference == WatchPreferenceInherit || preference == WatchPreferenceParticipate || preference == WatchPreferenceAll
}

func normalizeWatchModePreference(preference string) string {
	if preference == WatchPreferenceParticipate || preference == WatchPreferenceAll {
		return preference
	}
	return WatchPreferenceInherit
}

func resolveWatchModePreference(personal, org string) string {
	personal = normalizeWatchModePreference(personal)
	org = normalizeWatchModePreference(org)
	if org != WatchPreferenceInherit {
		return org
	}
	if personal != WatchPreferenceInherit {
		return personal
	}
	if setting.Service.AutoWatchNewRepos {
		return WatchPreferenceAll
	}
	return WatchPreferenceParticipate
}

func watchModePreferenceKeys(orgID int64) []string {
	keys := []string{user_model.SettingsKeyWatchMode}
	if orgID > 0 {
		keys = append(keys, orgWatchModeSettingKey(orgID))
	}
	return keys
}

// GetUserWatchModePreference returns the user's personal default for new repository access.
func GetUserWatchModePreference(ctx context.Context, userID int64) (string, error) {
	preference, err := user_model.GetUserSetting(ctx, userID, user_model.SettingsKeyWatchMode, WatchPreferenceInherit)
	if err != nil {
		return "", err
	}
	return normalizeWatchModePreference(preference), nil
}

// GetUserOrgWatchModePreference returns the user's override for an organization.
func GetUserOrgWatchModePreference(ctx context.Context, userID, orgID int64) (string, error) {
	if orgID <= 0 {
		return WatchPreferenceInherit, nil
	}
	preference, err := user_model.GetUserSetting(ctx, userID, orgWatchModeSettingKey(orgID), WatchPreferenceInherit)
	if err != nil {
		return "", err
	}
	return normalizeWatchModePreference(preference), nil
}

// GetUserOrgWatchModePreferences returns the user's overrides for the given organizations.
func GetUserOrgWatchModePreferences(ctx context.Context, userID int64, orgIDs []int64) (map[int64]string, error) {
	preferences := make(map[int64]string, len(orgIDs))
	if len(orgIDs) == 0 {
		return preferences, nil
	}

	keys := make([]string, 0, len(orgIDs))
	orgIDByKey := make(map[string]int64, len(orgIDs))
	for _, orgID := range orgIDs {
		preferences[orgID] = WatchPreferenceInherit
		key := orgWatchModeSettingKey(orgID)
		keys = append(keys, key)
		orgIDByKey[key] = orgID
	}

	settings, err := user_model.GetSettings(ctx, userID, keys)
	if err != nil {
		return nil, err
	}
	for key, setting := range settings {
		if orgID, ok := orgIDByKey[key]; ok {
			preferences[orgID] = normalizeWatchModePreference(setting.SettingValue)
		}
	}
	return preferences, nil
}

// ResolveWatchModePreference resolves organization override > personal default > instance default.
func ResolveWatchModePreference(ctx context.Context, userID, orgID int64) (string, error) {
	preferences, err := ResolveWatchModePreferencesForUsers(ctx, []int64{userID}, orgID)
	return preferences[userID], err
}

// ResolveWatchModePreferencesForUsers resolves preferences for multiple users with a single settings query.
func ResolveWatchModePreferencesForUsers(ctx context.Context, userIDs []int64, orgID int64) (map[int64]string, error) {
	preferences := make(map[int64]string, len(userIDs))
	if len(userIDs) == 0 {
		return preferences, nil
	}

	keys := watchModePreferenceKeys(orgID)
	settings := make([]*user_model.Setting, 0, len(userIDs)*len(keys))
	if err := db.GetEngine(ctx).
		In("user_id", userIDs).
		In("setting_key", keys).
		Find(&settings); err != nil {
		return nil, err
	}

	personal := make(map[int64]string, len(userIDs))
	org := make(map[int64]string, len(userIDs))
	orgKey := ""
	if orgID > 0 {
		orgKey = orgWatchModeSettingKey(orgID)
	}
	for _, setting := range settings {
		switch setting.SettingKey {
		case user_model.SettingsKeyWatchMode:
			personal[setting.UserID] = setting.SettingValue
		case orgKey:
			if orgKey != "" {
				org[setting.UserID] = setting.SettingValue
			}
		}
	}
	for _, userID := range userIDs {
		preferences[userID] = resolveWatchModePreference(personal[userID], org[userID])
	}
	return preferences, nil
}

// SetUserWatchModePreference updates the personal default; inheritance removes the setting.
func SetUserWatchModePreference(ctx context.Context, userID int64, preference string) error {
	return setWatchModePreference(ctx, userID, user_model.SettingsKeyWatchMode, preference)
}

// SetUserOrgWatchModePreference updates an organization override; inheritance removes the setting.
func SetUserOrgWatchModePreference(ctx context.Context, userID, orgID int64, preference string) error {
	if orgID <= 0 {
		return fmt.Errorf("%w: invalid organization ID", util.ErrInvalidArgument)
	}
	return setWatchModePreference(ctx, userID, orgWatchModeSettingKey(orgID), preference)
}

func setWatchModePreference(ctx context.Context, userID int64, key, preference string) error {
	if !IsValidWatchModePreference(preference) {
		return fmt.Errorf("%w: %s", ErrInvalidWatchModePreference, preference)
	}
	if preference == WatchPreferenceInherit {
		return user_model.DeleteUserSetting(ctx, userID, key)
	}
	return user_model.SetUserSetting(ctx, userID, key, preference)
}

// WatchRepoForNewAccess watches all activity on newly accessible repositories without overriding existing subscriptions.
func WatchRepoForNewAccess(ctx context.Context, doer *user_model.User, repo *Repository, watchAll bool) error {
	if !watchAll {
		return nil
	}
	watch, err := GetWatch(ctx, doer.ID, repo.ID)
	if err != nil {
		return err
	}
	if watch.ID != 0 || watch.Mode != WatchModeNone {
		return nil
	}
	explicit, err := hasExplicitWatchParticipation(ctx, doer.ID, repo.ID)
	if err != nil {
		return err
	}
	if explicit {
		return nil
	}
	if user_model.IsUserBlockedBy(ctx, doer, repo.OwnerID) {
		return user_model.ErrBlockedUser
	}
	return watchRepoByMode(ctx, watch, WatchModeNormal)
}
