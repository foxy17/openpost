package accountfeatures

import (
	"testing"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
	"github.com/stretchr/testify/require"
)

func TestUnifiedLoginCommentsNeedNoPagePermission(t *testing.T) {
	t.Parallel()
	s := NewService(nil, map[string]platform.Adapter{"instagram": platform.NewInstagramAdapter("", "", "")}, nil)
	account := models.SocialAccount{Platform: "instagram", GrantedScopes: "instagram_basic instagram_manage_comments", CapabilityState: `{"connection_type":"unified_login"}`}

	_, missing, _, supported := s.supportFor(t.Context(), account, FeatureEngagement)
	require.True(t, supported)
	require.Empty(t, missing)

	account.CapabilityState = `{"connection_type":"facebook_login"}`
	_, missing, _, _ = s.supportFor(t.Context(), account, FeatureEngagement)
	require.Equal(t, []string{"pages_read_engagement"}, missing)

	account.CapabilityState = `{"connection_type":"unified_login"}`
	account.GrantedScopes = "instagram_basic"
	_, missing, _, _ = s.supportFor(t.Context(), account, FeatureEngagement)
	require.Equal(t, []string{"instagram_manage_comments"}, missing)
}
