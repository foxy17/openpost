package platform

import (
	"slices"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/settingx"
)

// CommentScopes returns the permissions an account needs for comments. Unified
// Login connects Instagram without a Facebook Page, so Meta never grants it a
// Page permission and its comment endpoints do not require one.
// https://developers.facebook.com/docs/instagram-platform/comment-moderation
func CommentScopes(account models.SocialAccount, support EngagementSupport) []string {
	if account.Platform != providerInstagram {
		return support.RequiredScopes
	}
	state := settingx.ReadPersistedStrings(account.CapabilityState, "Instagram account capability state")
	if state["connection_type"] != "unified_login" {
		return support.RequiredScopes
	}
	return slices.DeleteFunc(slices.Clone(support.RequiredScopes), func(scope string) bool {
		return scope == "pages_read_engagement"
	})
}
