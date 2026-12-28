package platform

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	reelMetaBase = `{"like_count":29,"comments_count":6,"media_type":"VIDEO"}`
	reelCore     = `{"data":[{"name":"views","values":[{"value":1300}]},{"name":"reach","values":[{"value":1050}]}]}`
	reelRefused  = `{"error":{"message":"unsupported metric","code":100}}`
)

// answerReel answers one reel's requests by the first metric each one asks for.
func answerReel(t *testing.T, base string, answers map[string]string) *[]string {
	t.Helper()
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	asked := &[]string{}
	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/insights") {
			require.Contains(t, r.URL.Query().Get("fields"), "media_type")
			return jsonResponse(r, base), nil
		}
		metrics := r.URL.Query().Get("metric")
		*asked = append(*asked, metrics)
		first, _, _ := strings.Cut(metrics, ",")
		body, known := answers[first]
		if !known {
			body = reelRefused
		}
		response := jsonResponse(r, body)
		if strings.Contains(body, `"error"`) {
			response.StatusCode = http.StatusBadRequest
		}
		return response, nil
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
	answerReel(t, reelMetaBase, map[string]string{
		"views":                   reelCore,
		"ig_reels_avg_watch_time": `{"data":[{"name":"ig_reels_avg_watch_time","values":[{"value":14250}]},{"name":"ig_reels_video_view_total_time","values":[{"value":18525000}]},{"name":"reels_skip_rate","values":[{"value":41.37}]},{"name":"total_interactions","values":[{"value":39}]}]}`,
		"viewers":                 `{"data":[{"name":"viewers","values":[{"value":1056}]},{"name":"total_views","values":[{"value":1310}]}]}`,
	})
	measured := reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "short_video")

	require.EqualValues(t, 1300, measured[MetricViews].Value)
	require.EqualValues(t, 29, measured[MetricLikes].Value)
	require.Equal(t, AnalyticsMetricAggregationLifetimeTotal, measured[MetricViews].Aggregation)
	require.EqualValues(t, 14250, measured[MetricAverageViewDuration].Value)
	require.Equal(t, AnalyticsMetricUnitMilliseconds, measured[MetricAverageViewDuration].Unit)
	require.Equal(t, AnalyticsMetricAggregationCurrentSnapshot, measured[MetricAverageViewDuration].Aggregation)
	require.EqualValues(t, 18525000, measured["total_watch_time"].Value)
	require.EqualValues(t, 4137, measured["skip_rate"].Value)
	require.Equal(t, AnalyticsMetricUnitBasisPoints, measured["skip_rate"].Unit)
	require.EqualValues(t, 1056, measured["viewers"].Value)
	require.EqualValues(t, 1310, measured["total_views"].Value)
	require.NotContains(t, measured, "facebook_views", "a refused counter stays missing instead of becoming zero")
}

func TestReelInsightsNeverCostTheMainNumbers(t *testing.T) {
	asked := answerReel(t, reelMetaBase, map[string]string{
		"views":                   reelCore,
		"ig_reels_avg_watch_time": `{"error":{"message":"limit","code":80002}}`,
	})
	measured := reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "short_video")
	require.EqualValues(t, 1300, measured[MetricViews].Value)
	require.NotContains(t, measured, MetricAverageViewDuration)
	require.Len(t, *asked, 2, "a rate limit stops the remaining extra requests")
}

func TestReelInsightsAreAskedOnlyWhereInstagramHasThem(t *testing.T) {
	answers := map[string]string{"views": reelCore}
	asked := answerReel(t, `{"like_count":1,"comments_count":0,"media_type":"IMAGE"}`, answers)
	reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "")
	require.Len(t, *asked, 1, "a photo has no watch time")

	asked = answerReel(t, reelMetaBase, answers)
	reelMeasurements(t, NewInstagramAdapter("id", "secret", ""), "story")
	require.Len(t, *asked, 1, "a story is not a reel")

	asked = answerReel(t, reelMetaBase, answers)
	reelMeasurements(t, NewInstagramLoginAdapter("id", "secret", ""), "short_video")
	require.NotContains(t, strings.Join(*asked, ","), "viewers", "Instagram Login does not offer the wider totals")
}
