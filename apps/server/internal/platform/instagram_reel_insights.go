package platform

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
)

// reelInsight is one reel counter Instagram offers beside the usual ones.
type reelInsight struct {
	metric      string
	unit        AnalyticsMetricUnit
	aggregation AnalyticsMetricAggregation
	multiplier  float64
}

func reelCount(metric string) reelInsight {
	return reelInsight{metric, AnalyticsMetricUnitCount, AnalyticsMetricAggregationLifetimeTotal, 1}
}

// Averages and rates describe the latest reading and cannot be summed.
var reelInsights = map[string]reelInsight{
	"ig_reels_avg_watch_time":        {MetricAverageViewDuration, AnalyticsMetricUnitMilliseconds, AnalyticsMetricAggregationCurrentSnapshot, 1},
	"ig_reels_video_view_total_time": {"total_watch_time", AnalyticsMetricUnitMilliseconds, AnalyticsMetricAggregationLifetimeTotal, 1},
	"reels_skip_rate":                {"skip_rate", AnalyticsMetricUnitBasisPoints, AnalyticsMetricAggregationCurrentSnapshot, 100},
	"total_interactions":             reelCount("total_interactions"),
	"viewers":                        reelCount("viewers"),
	"total_views":                    reelCount("total_views"),
	"total_viewers":                  reelCount("total_viewers"),
	"total_likes":                    reelCount("total_likes"),
	"total_comments":                 reelCount("total_comments"),
	"crossposted_views":              reelCount("crossposted_views"),
	"facebook_views":                 reelCount("facebook_views"),
}

// FetchAccountAnalyticsMeasurements describes the account counters unchanged.
func (i *InstagramAdapter) FetchAccountAnalyticsMeasurements(ctx context.Context, accessToken string, input AccountAnalyticsRequest) (AnalyticsMeasurements, error) {
	values, err := i.FetchAccountAnalytics(ctx, accessToken, input)
	if err != nil {
		return nil, err
	}
	return describedInstagramValues(values, AnalyticsMetricSubjectAccount), nil
}

// FetchContentAnalyticsMeasurements adds watch time, skip rate and the wider
// totals to a reel's usual counters.
func (i *InstagramAdapter) FetchContentAnalyticsMeasurements(ctx context.Context, accessToken string, input ContentAnalyticsRequest) (AnalyticsMeasurements, error) {
	values, videos, err := i.fetchContentValues(ctx, accessToken, input)
	if err != nil {
		return nil, err
	}
	measured := describedInstagramValues(values, AnalyticsMetricSubjectContent)
	// Several posts in one output would need their averages weighed, so only a
	// single reel gets them. A story is a video without reel insights.
	if len(videos) == 1 && input.Profile != "story" && input.OutputProfile != "instagram.story" {
		i.addReelInsights(ctx, accessToken, videos[0], measured)
	}
	return measured, nil
}

// addReelInsights reads the extra counters in groups that Instagram refuses
// together. They never cost the main numbers: a failure leaves them out.
func (i *InstagramAdapter) addReelInsights(ctx context.Context, accessToken, externalID string, measured AnalyticsMeasurements) {
	groups := [][]string{{"ig_reels_avg_watch_time", "ig_reels_video_view_total_time", "reels_skip_rate", "total_interactions"}}
	if !i.instagramLogin {
		groups = append(groups, []string{"viewers", "total_views", "total_viewers", "total_likes", "total_comments"})
	}
	// Refused unless the reel is also shared to Facebook.
	groups = append(groups, []string{"crossposted_views", "facebook_views"})
	for _, metrics := range groups {
		response, err := fetchMetaInsights(ctx, i.graphURL(externalID+"/insights"), accessToken, metrics)
		if err != nil {
			if isMetaInsightParameterError(err) {
				continue
			}
			log.Printf("instagram reel insights for %s: %v", externalID, err)
			var refused *HTTPError
			if ctx.Err() != nil || errors.As(err, &refused) && refused.StatusCode == http.StatusTooManyRequests {
				return
			}
			continue
		}
		for _, item := range response.Data {
			insight, known := reelInsights[item.Name]
			if !known {
				continue
			}
			if value, ok := analyticsFloat(metaInsightValue(item)); ok {
				measured[insight.metric] = AnalyticsMeasurement{
					Value:                   int64(math.Round(value * insight.multiplier)),
					AnalyticsMetricMetadata: AnalyticsMetricMetadata{Unit: insight.unit, Aggregation: insight.aggregation, Source: "instagram"},
				}
			}
		}
	}
}

func describedInstagramValues(values AnalyticsValues, subject string) AnalyticsMeasurements {
	measured := make(AnalyticsMeasurements, len(values))
	for metric, value := range values {
		if meta, ok := LegacyAnalyticsMetricMetadata(subject, metric, "instagram"); ok {
			measured[metric] = AnalyticsMeasurement{Value: value, AnalyticsMetricMetadata: meta}
		}
	}
	return measured
}

func analyticsFloat(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var number float64
	if json.Unmarshal(raw, &number) == nil {
		return number, true
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return 0, false
	}
	number, err := strconv.ParseFloat(text, 64)
	return number, err == nil && !math.IsNaN(number) && !math.IsInf(number, 0)
}
