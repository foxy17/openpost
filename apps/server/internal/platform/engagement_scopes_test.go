package platform

import (
	"testing"

	"github.com/openpost/backend/internal/models"
	"github.com/stretchr/testify/require"
)

func TestCommentScopesFollowTheInstagramSignIn(t *testing.T) {
	t.Parallel()
	support := NewInstagramAdapter("", "", "").EngagementSupport()
	for _, tt := range []struct {
		name  string
		state string
		want  []string
	}{
		{"Unified Login has no Page", `{"connection_type":"unified_login"}`, []string{"instagram_manage_comments"}},
		{"Page-linked login", `{"connection_type":"facebook_login"}`, []string{"instagram_manage_comments", "pages_read_engagement"}},
		{"account saved before sign-in types", `{}`, []string{"instagram_manage_comments", "pages_read_engagement"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, CommentScopes(models.SocialAccount{Platform: "instagram", CapabilityState: tt.state}, support))
		})
	}

	facebook := NewFacebookAdapter("", "", "").EngagementSupport()
	require.Equal(t, facebook.RequiredScopes, CommentScopes(models.SocialAccount{Platform: "facebook", CapabilityState: `{"connection_type":"unified_login"}`}, facebook))
}
