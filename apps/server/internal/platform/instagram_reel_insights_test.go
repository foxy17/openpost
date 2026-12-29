package platform

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	reelBase = `{"like_count":29,"comments_count":6,"media_type":"VIDEO"}`
	// limited stands in for a counter that hits Instagram's rate limit.
	limited = -1
)

var reelCore = map[string]float64{"views": 1300, "reach": 1050, "saved": 3, "shares": 6, "reposts": 1}

// answerReel plays Instagram: a request gets the counters it names, and one
// unknown counter refuses the whole request. It returns what was asked.
func answerReel(t *testing.T, base string, extra map[string]float64) *[]string {
	t.Helper()
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	known := maps.Clone(reelCore)
	maps.Copy(known, extra)
	asked := &[]string{}
	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/insights") {
			require.Contains(t, r.URL.Query().Get("fields"), "media_type")
			return jsonResponse(r, base), nil
		}
		requested := r.URL.Query().Get("metric")
		*asked = append(*asked, requested)
		data := []map[string]any{}
		for name := range strings.SplitSeq(requested, ",") {
			value, ok := known[name]
			if !ok || value == limited {
				code := "100"
				if ok {
					code = "80002"
				}
				response := jsonResponse(r, `{"error":{"message":"refused","code":`+code+`}}`)
				response.StatusCode = http.StatusBadRequest
				return response, nil
			}
			data = append(data, map[string]any{"name": name, "values": []map[string]any{{"value": value}}})
		}
		body, err := json.Marshal(map[string]any{"data": data})
		require.NoError(t, err)
		return jsonResponse(r, string(body)), nil
	})}
	return asked
}

func reelMeasurements(t *testing.T, adapter *InstagramAdapter, profile string) AnalyticsMeasurements {
	t.Helper()
	measured, err := adapter.FetchContentAnalyticsMeasurements(t.Context(), "token", ContentAnalyticsRequest{ExternalIDs: []string{"1"}, Profile: profile})
	require.NoError(t, err)
	_, _, err = measured.ValuesAndMetadata("instagram")
	require.NoError(t, err)
	return measured
}

func TestReelInsightsKeepWatchTimeAndSkipRateInTheirOwnUnits(t *testing.T) {
	asked := answerReel(t, reelBase, map[string]float64{
		"ig_reels_avg_watch_time": 14250, "ig_reels_video_view_total_time": 18525000, "reels_skip_rate": 41.37, "total_interactions": 39,
		"viewers": 1056, "total_views": 1310, "total_viewers": 1060, "total_likes": 29, "total_comments": 6,
	})
	measured := reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "short_video")

	for metric, want := range map[string]int64{
		MetricViews: 1300, MetricLikes: 29, MetricAverageViewDuration: 14250, "total_watch_time": 18525000, "skip_rate": 4137,
		"total_interactions": 39, "viewers": 1056, "total_views": 1310, "total_viewers": 1060, "total_likes": 29, "total_comments": 6,
	} {
		require.Contains(t, measured, metric)
		require.Equal(t, want, measured[metric].Value, metric)
	}
	require.Equal(t, AnalyticsMetricAggregationLifetimeTotal, measured[MetricViews].Aggregation)
	require.Equal(t, AnalyticsMetricUnitMilliseconds, measured[MetricAverageViewDuration].Unit)
	require.Equal(t, AnalyticsMetricAggregationCurrentSnapshot, measured[MetricAverageViewDuration].Aggregation)
	require.Equal(t, AnalyticsMetricUnitBasisPoints, measured["skip_rate"].Unit)

	require.Contains(t, *asked, "crossposted_views,facebook_views")
	require.NotContains(t, measured, "facebook_views", "a refused counter stays missing instead of becoming zero")
}

func TestReelInsightsNeverCostTheMainNumbers(t *testing.T) {
	asked := answerReel(t, reelBase, map[string]float64{"ig_reels_avg_watch_time": limited})
	measured := reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "short_video")
	require.EqualValues(t, 1300, measured[MetricViews].Value)
	require.NotContains(t, measured, MetricAverageViewDuration)
	require.Len(t, *asked, 2, "a rate limit stops the remaining extra requests")
}

func TestReelInsightsAreAskedOnlyWhereInstagramHasThem(t *testing.T) {
	asked := answerReel(t, `{"like_count":1,"comments_count":0,"media_type":"IMAGE"}`, nil)
	reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "")
	require.Len(t, *asked, 1, "a photo has no watch time")

	asked = answerReel(t, reelBase, map[string]float64{"replies": 2})
	reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "story")
	require.Equal(t, []string{"views,reach,replies,shares"}, *asked, "a story is not a reel")

	asked = answerReel(t, reelBase, nil)
	reelMeasurements(t, NewInstagramLoginAdapter("id", "secret", ""), "short_video")
	require.Contains(t, strings.Join(*asked, " "), "reels_skip_rate")
	require.NotContains(t, strings.Join(*asked, " "), "viewers", "Instagram Login does not offer the wider totals")
}
