package analytics

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
)

const (
	instagramHourlyWindow = 7 * 24 * time.Hour
	instagramGrowthWindow = 30 * 24 * time.Hour
	// A reading lands just after the sweep that asked for it. Coming due a
	// little early keeps it on the same sweep of the next hour.
	instagramReadingSlack = 5 * time.Minute
)

// PostGrowth is every stored reading of one published output, oldest first.
type PostGrowth struct {
	RenditionID string        `json:"rendition_id"`
	AccountID   string        `json:"account_id"`
	Platform    string        `json:"platform"`
	PublishedAt time.Time     `json:"published_at"`
	Points      []GrowthPoint `json:"points" nullable:"false"`
	// Metadata says how to read each metric: its unit, and whether it adds up.
	Metadata map[string]platform.AnalyticsMetricMetadata `json:"metric_metadata"`
}

type GrowthPoint struct {
	CapturedAt time.Time                `json:"captured_at"`
	Metrics    platform.AnalyticsValues `json:"metrics"`
}

// instagramContentCadence reads a post often enough to draw its growth by the
// hour. Reels keep finding viewers after a week, so a daily reading follows.
func instagramContentCadence(age time.Duration) time.Duration {
	switch {
	case age < instagramHourlyWindow:
		return time.Hour
	case age < instagramGrowthWindow:
		return 24 * time.Hour
	default:
		return 0
	}
}

// nextInstagramReading ignores unchanged numbers: a flat hour is part of the
// growth, and backing off would hide when it ends.
func nextInstagramReading(cadence time.Duration, now time.Time) time.Time {
	if cadence <= 0 {
		return time.Time{}
	}
	return now.Add(cadence - instagramReadingSlack)
}

// PostGrowth returns the stored Instagram readings of one post. Other networks
// are left out: they are read less often, and some limit derived history.
func (s *Service) PostGrowth(ctx context.Context, workspaceID, publicationID string) ([]PostGrowth, error) {
	growth := []PostGrowth{}
	var snapshots []models.AnalyticsRenditionSnapshot
	if err := s.db.NewSelect().Model(&snapshots).
		Column("rendition_id", "social_account_id", "platform", "metrics_json", "metric_metadata_json", "captured_at").
		Where("workspace_id = ?", workspaceID).
		// Through the renditions, so the per-rendition history index serves the read.
		Where("rendition_id IN (?)", s.db.NewSelect().Model((*models.Rendition)(nil)).Column("id").
			Where("publication_id = ?", publicationID).Where("platform = 'instagram'")).
		Order("rendition_id", "captured_at").
		Scan(ctx); err != nil {
		return nil, fmt.Errorf("load post growth: %w", err)
	}
	if len(snapshots) == 0 {
		return growth, nil
	}
	publishedAt, err := s.renditionPublishedAt(ctx, publicationID)
	if err != nil {
		return nil, err
	}
	for _, snapshot := range snapshots {
		if last := len(growth) - 1; last < 0 || growth[last].RenditionID != snapshot.RenditionID {
			growth = append(growth, PostGrowth{RenditionID: snapshot.RenditionID, AccountID: snapshot.SocialAccountID,
				Platform: snapshot.Platform, PublishedAt: publishedAt, Points: []GrowthPoint{},
				Metadata: map[string]platform.AnalyticsMetricMetadata{}})
		}
		current := &growth[len(growth)-1]
		values, metadata := decodeAnalyticsMetrics(snapshot.MetricsJSON, snapshot.MetricMetadataJSON, platform.AnalyticsMetricSubjectContent, snapshot.Platform)
		current.Points = append(current.Points, GrowthPoint{CapturedAt: snapshot.CapturedAt, Metrics: values})
		maps.Copy(current.Metadata, metadata)
	}
	return growth, nil
}
