package engagement

import (
	"testing"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
	"github.com/stretchr/testify/require"
)

func TestUnifiedLoginCollectsCommentsWithoutPagePermission(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		connection string
		collects   bool
	}{{"unified_login", true}, {"facebook_login", false}} {
		t.Run(tt.connection, func(t *testing.T) {
			t.Parallel()
			s := admissionTestService(t)
			s.SetProvider("instagram", platform.NewInstagramAdapter("", "", ""))
			for _, query := range []string{
				`UPDATE social_accounts SET platform = 'instagram', granted_scopes = 'instagram_basic instagram_manage_comments', capability_state_json = '{"connection_type":"` + tt.connection + `"}' WHERE id = 'a'`,
				`UPDATE renditions SET platform = 'instagram', external_id = 'remote-post' WHERE id = 'r'`,
			} {
				_, err := s.db.ExecContext(t.Context(), query)
				require.NoError(t, err)
			}
			var account models.SocialAccount
			require.NoError(t, s.db.NewSelect().Model(&account).Where("id = 'a'").Scan(t.Context()))

			queued, err := s.RefreshWorkspace(t.Context(), Actor{UserID: "u"}, "w", true)
			require.NoError(t, err)
			require.Equal(t, tt.collects, queued > 0)
			require.Equal(t, tt.collects, s.hasExternalDiscoveryScopes(account))
			require.Equal(t, tt.collects, s.automationAccountEligibility(account) == nil)
		})
	}
}
