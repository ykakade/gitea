// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

import (
	"net/http"

	"gitea.dev/models/organization"
	repo_model "gitea.dev/models/repo"
	"gitea.dev/models/unit"
	user_model "gitea.dev/models/user"
	"gitea.dev/modules/optional"
	"gitea.dev/modules/setting"
	"gitea.dev/modules/templates"
	"gitea.dev/services/context"
	"gitea.dev/services/user"
)

const tplSettingsNotifications templates.TplName = "user/settings/notifications"

// Notifications render user's notifications settings
func Notifications(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("notifications")
	ctx.Data["PageIsSettingsNotifications"] = true
	ctx.Data["EmailNotificationsPreference"] = ctx.Doer.EmailNotificationsPreference

	actionsEmailPref, err := user_model.GetUserSetting(ctx, ctx.Doer.ID, user_model.SettingsKeyEmailNotificationGiteaActions, user_model.SettingEmailNotificationGiteaActionsFailureOnly)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["ActionsEmailNotificationsPreference"] = actionsEmailPref

	watchPreference, err := repo_model.GetUserWatchModePreference(ctx, ctx.Doer.ID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["WatchModePreference"] = watchPreference

	orgs, err := organization.GetUserOrgsList(ctx, ctx.Doer)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	orgIDs := make([]int64, len(orgs))
	for i, org := range orgs {
		orgIDs[i] = org.ID
	}
	orgWatchPreferences, err := repo_model.GetUserOrgWatchModePreferences(ctx, ctx.Doer.ID, orgIDs)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.Data["Organizations"] = orgs
	ctx.Data["OrgWatchModePreferences"] = orgWatchPreferences

	ctx.HTML(http.StatusOK, tplSettingsNotifications)
}

// NotificationsEmailPost set user's email notification preference
func NotificationsEmailPost(ctx *context.Context) {
	if !setting.Service.EnableNotifyMail {
		ctx.NotFound()
		return
	}

	preference := ctx.FormString("preference")
	if !(preference == user_model.EmailNotificationsEnabled ||
		preference == user_model.EmailNotificationsOnMention ||
		preference == user_model.EmailNotificationsDisabled ||
		preference == user_model.EmailNotificationsAndYourOwn) {
		ctx.Flash.Error(ctx.Tr("invalid_data", preference))
		ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
		return
	}
	opts := &user.UpdateOptions{
		EmailNotificationsPreference: optional.Some(preference),
	}
	if err := user.UpdateUser(ctx, ctx.Doer, opts); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Flash.Success(ctx.Tr("settings.email_preference_set_success"))
	ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
}

// NotificationsWatchPost sets user's default watch mode for new repository access
func NotificationsWatchPost(ctx *context.Context) {
	preference := ctx.FormString("preference")
	if !repo_model.IsValidWatchModePreference(preference) {
		ctx.Flash.Error(ctx.Tr("invalid_data", preference))
		ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
		return
	}
	if err := repo_model.SetUserWatchModePreference(ctx, ctx.Doer.ID, preference); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Flash.Success(ctx.Tr("settings.watch_mode.updated"))
	ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
}

// NotificationsOrgWatchPost sets user's watch mode override for one of their organizations
func NotificationsOrgWatchPost(ctx *context.Context) {
	preference := ctx.FormString("preference")
	if !repo_model.IsValidWatchModePreference(preference) {
		ctx.Flash.Error(ctx.Tr("invalid_data", preference))
		ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
		return
	}

	orgID := ctx.FormInt64("org_id")
	if orgID <= 0 {
		ctx.Flash.Error(ctx.Tr("settings.watch_mode.invalid_org"))
		ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
		return
	}
	isMember, err := organization.IsOrganizationMember(ctx, orgID, ctx.Doer.ID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if !isMember {
		ctx.Flash.Error(ctx.Tr("settings.watch_mode.invalid_org"))
		ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
		return
	}

	if err := repo_model.SetUserOrgWatchModePreference(ctx, ctx.Doer.ID, orgID, preference); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Flash.Success(ctx.Tr("settings.watch_mode.updated"))
	ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
}

// NotificationsActionsEmailPost set user's email notification preference on Gitea Actions
func NotificationsActionsEmailPost(ctx *context.Context) {
	if !setting.Actions.Enabled || unit.TypeActions.UnitGlobalDisabled() {
		ctx.NotFound()
		return
	}

	preference := ctx.FormString("preference")
	if !(preference == user_model.SettingEmailNotificationGiteaActionsAll ||
		preference == user_model.SettingEmailNotificationGiteaActionsDisabled ||
		preference == user_model.SettingEmailNotificationGiteaActionsFailureOnly) {
		ctx.Flash.Error(ctx.Tr("invalid_data", preference))
		ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
		return
	}
	if err := user_model.SetUserSetting(ctx, ctx.Doer.ID, user_model.SettingsKeyEmailNotificationGiteaActions, preference); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Flash.Success(ctx.Tr("settings.email_preference_set_success"))
	ctx.Redirect(setting.AppSubURL + "/user/settings/notifications")
}
