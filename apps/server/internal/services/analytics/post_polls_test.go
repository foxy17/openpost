package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
	"github.com/stretchr/testify/require"
)

type pollAdapter struct {
	fakeAnalyticsAdapter
	results *platform.PollResults
	err     error
	asked   []string
}

func (p *pollAdapter) FetchPollResults(_ context.Context, _, externalID string) (*platform.PollResults, error) {
	p.asked = append(p.asked, externalID)
	return p.results, p.err
}

func TestPollVotesAreReadWithThePostsNumbers(t *testing.T) {
	t.Parallel()
	db := newAnalyticsTestDB(t)
	account := seedAnalyticsAccount(t, db, "")
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
	rendition := seedReel(t, db, &account, now)
	post := models.PublicationSegment{ID: "post-part", PublicationID: rendition.PublicationID, Position: 7, SettingsJSON: "{}", CreatedAt: now, UpdatedAt: now}
	_, err := db.NewInsert().Model(&post).Exec(t.Context())
	require.NoError(t, err)
	output := models.RenditionSegment{ID: "output-part", RenditionID: rendition.ID, PublicationSegmentID: post.ID, SettingsJSON: "{}", SourceOverridesJSON: "[]",
		Status: models.RenditionStatusPublished, ExternalID: "123", CreatedAt: now, UpdatedAt: now}
	_, err = db.NewInsert().Model(&output).Exec(t.Context())
	require.NoError(t, err)

	end := now.Add(72 * time.Hour)
	adapter := &pollAdapter{
		fakeAnalyticsAdapter: fakeAnalyticsAdapter{support: platform.AnalyticsSupport{Content: true}, content: platform.AnalyticsValues{platform.MetricViews: 3}},
		results: &platform.PollResults{TotalVotes: 4, EndsAt: &end, Options: []platform.PollOptionResult{
			{Text: "Let her in", Share: 0.25}, {Text: "Trust the dog", Share: 0.75},
		}},
	}
	service := NewService(db, staticTokenSource{})
	service.SetProvider("instagram", adapter)
	service.SetFeatureGate(alwaysEnabledGate{})
	service.now = func() time.Time { return now }
	read := func(workspaceID string) []PostPoll {
		t.Helper()
		polls, err := service.PostPolls(t.Context(), workspaceID, rendition.PublicationID)
		require.NoError(t, err)
		return polls
	}
	settings := func(table, value string) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), "UPDATE "+table+" SET settings_json = ?::jsonb", value)
		require.NoError(t, err)
	}

	require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
	require.Empty(t, adapter.asked, "a post without a poll costs no extra request")
	require.Empty(t, read(account.WorkspaceID))

	settings("rendition_segments", `{"poll_options":"Let her in\nTrust the dog"}`)
	require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
	require.Equal(t, []string{"123"}, adapter.asked)
	polls := read(account.WorkspaceID)
	require.Len(t, polls, 1)
	require.Equal(t, account.ID, polls[0].AccountID)
	require.Equal(t, adapter.results.Options, polls[0].Options)
	require.EqualValues(t, 4, polls[0].TotalVotes)
	require.True(t, end.Equal(*polls[0].EndsAt))
	require.True(t, now.Equal(polls[0].CheckedAt))
	require.Empty(t, read("another-workspace"))

	// A failed check keeps the last votes and the post's other numbers.
	first := now
	now = now.Add(time.Hour)
	adapter.err = errors.New("refused")
	require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
	require.True(t, first.Equal(read(account.WorkspaceID)[0].CheckedAt))
	state, err := service.loadState(t.Context(), subjectRendition, rendition.ID)
	require.NoError(t, err)
	require.True(t, now.Equal(state.LastSuccessAt))

	// The poll can also come from the post's shared settings.
	adapter.err, adapter.results.TotalVotes = nil, 9
	settings("rendition_segments", `{}`)
	settings("publication_segments", `{"poll_options":"Let her in\nTrust the dog"}`)
	require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
	require.EqualValues(t, 9, read(account.WorkspaceID)[0].TotalVotes)

	// Or from the output itself. Votes are read until a day after voting ends.
	settings("publication_segments", `{}`)
	settings("renditions", `{"poll_options":"Let her in\nTrust the dog"}`)
	adapter.results.TotalVotes = 12
	now = end.Add(24 * time.Hour)
	require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
	require.EqualValues(t, 12, read(account.WorkspaceID)[0].TotalVotes)
	asked := len(adapter.asked)
	now = now.Add(time.Hour)
	require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
	require.Len(t, adapter.asked, asked)
}
