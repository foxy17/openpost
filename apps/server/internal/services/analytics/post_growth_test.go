package analytics

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

func seedReel(t *testing.T, db *bun.DB, account *models.SocialAccount, now time.Time) models.Rendition {
	t.Helper()
	account.Platform = "instagram"
	_, err := db.NewUpdate().Model(account).Column("platform").WherePK().Exec(t.Context())
	require.NoError(t, err)
	publication := seedAnalyticsPublication(t, db, account.WorkspaceID, "reel", now)
	rendition := models.Rendition{ID: "reel-rendition", PublicationID: publication.ID, SocialAccountID: account.ID, Platform: "instagram",
		TargetKey: "instagram", Status: models.RenditionStatusPublished, ExternalID: "123", CreatedAt: now, UpdatedAt: now}
	_, err = db.NewInsert().Model(&rendition).Exec(t.Context())
	require.NoError(t, err)
	return rendition
}

func TestInstagramPostsAreMeasuredHourlyForAWeekThenDailyForAMonth(t *testing.T) {
	day := 24 * time.Hour
	for age, want := range map[time.Duration]time.Duration{
		time.Minute: time.Hour, 23 * time.Hour: time.Hour, 6 * day: time.Hour, 8 * day: day, 29 * day: day, 31 * day: 0,
	} {
		require.Equal(t, want, providerContentCadence("instagram", age), age.String())
	}
	require.Equal(t, 12*time.Hour, providerContentCadence("facebook", 2*day), "other networks keep their schedule")
}

func TestInstagramReadingsStayHourlyWhenNumbersDoNotMove(t *testing.T) {
	t.Parallel()
	db := newAnalyticsTestDB(t)
	account := seedAnalyticsAccount(t, db, "")
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
	rendition := seedReel(t, db, &account, now)
	adapter := &fakeAnalyticsAdapter{support: platform.AnalyticsSupport{Content: true}, content: platform.AnalyticsValues{platform.MetricViews: 3}}
	service := NewService(db, staticTokenSource{})
	service.SetProvider("instagram", adapter)
	service.SetFeatureGate(alwaysEnabledGate{})
	service.now = func() time.Time { return now }

	for range 4 {
		require.NoError(t, service.syncRendition(t.Context(), rendition.ID))
		// The sweep runs every 15 minutes and its reading lands seconds later, so
		// the sweep one hour on has to find this post due.
		due, err := service.subjectDue(t.Context(), subjectRendition, rendition.ID, account, now.Add(time.Hour-10*time.Second))
		require.NoError(t, err)
		require.True(t, due)
		early, err := service.subjectDue(t.Context(), subjectRendition, rendition.ID, account, now.Add(45*time.Minute))
		require.NoError(t, err)
		require.False(t, early)
		now = now.Add(time.Hour)
	}
}

func TestInstagramPostsStayListedAfterTheFirstWeek(t *testing.T) {
	t.Parallel()
	db := newAnalyticsTestDB(t)
	account := seedAnalyticsAccount(t, db, "")
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
	seedReel(t, db, &account, now)
	service := NewService(db, staticTokenSource{})
	for days, want := range map[int]int{3: 1, 20: 1, 31: 0} {
		listed, err := service.listAnalyticsRenditions(t.Context(), account.WorkspaceID, false, now.AddDate(0, 0, days))
		require.NoError(t, err)
		require.Len(t, listed, want, "%d days", days)
	}
}

func TestPostGrowthReturnsEveryReadingInOrder(t *testing.T) {
	t.Parallel()
	db := newAnalyticsTestDB(t)
	account := seedAnalyticsAccount(t, db, "")
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
	rendition := seedReel(t, db, &account, now)
	read := func(id string, at time.Time, metadata string, values platform.AnalyticsValues) {
		metrics, err := json.Marshal(values)
		require.NoError(t, err)
		_, err = db.NewInsert().Model(&models.AnalyticsRenditionSnapshot{ID: id, WorkspaceID: account.WorkspaceID, PublicationID: rendition.PublicationID,
			RenditionID: rendition.ID, SocialAccountID: account.ID, Platform: "instagram", MetricsJSON: string(metrics), MetricMetadataJSON: metadata, CaptureKey: id, CapturedAt: at}).Exec(t.Context())
		require.NoError(t, err)
	}
	read("second", now.Add(time.Hour), `{"views":{"unit":"count","aggregation":"lifetime_total"},"average_view_duration":{"unit":"milliseconds","aggregation":"current_snapshot"}}`, platform.AnalyticsValues{platform.MetricViews: 90, platform.MetricAverageViewDuration: 14250})
	read("first", now, "{}", platform.AnalyticsValues{platform.MetricViews: 40})
	service := NewService(db, staticTokenSource{})

	growth, err := service.PostGrowth(t.Context(), account.WorkspaceID, rendition.PublicationID)
	require.NoError(t, err)
	require.Len(t, growth, 1)
	require.Equal(t, rendition.ID, growth[0].RenditionID)
	require.True(t, now.Add(-time.Hour).Equal(growth[0].PublishedAt))
	require.Len(t, growth[0].Points, 2)
	require.True(t, now.Equal(growth[0].Points[0].CapturedAt))
	require.EqualValues(t, 40, growth[0].Points[0].Metrics[platform.MetricViews])
	require.NotContains(t, growth[0].Points[0].Metrics, platform.MetricAverageViewDuration)
	require.EqualValues(t, 14250, growth[0].Points[1].Metrics[platform.MetricAverageViewDuration])

	require.Equal(t, platform.AnalyticsMetricUnitMilliseconds, growth[0].Metadata[platform.MetricAverageViewDuration].Unit)
	require.Equal(t, platform.AnalyticsMetricAggregationLifetimeTotal, growth[0].Metadata[platform.MetricViews].Aggregation)

	other, err := service.PostGrowth(t.Context(), "another-workspace", rendition.PublicationID)
	require.NoError(t, err)
	require.Empty(t, other)
}
