package platform

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// instagramPollServer records container requests and answers the publish call.
func instagramPollServer(t *testing.T, publishResponse string) *[]map[string]string {
	t.Helper()
	t.Setenv("META_GRAPH_API_VERSION", "v25.0")
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	containers := &[]map[string]string{}
	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodGet:
			return jsonResponse(r, `{"status_code":"FINISHED"}`), nil
		case strings.HasSuffix(r.URL.Path, "/media_publish"):
			return jsonResponse(r, publishResponse), nil
		default:
			require.NoError(t, r.ParseForm())
			values := map[string]string{}
			for key := range r.PostForm {
				values[key] = r.PostForm.Get(key)
			}
			*containers = append(*containers, values)
			return jsonResponse(r, `{"id":"container-1"}`), nil
		}
	})}
	return containers
}

func instagramPollRequest(profile string, mimes ...string) *PublishRequest {
	req := &PublishRequest{Profile: profile, Content: "Tea or coffee?", Settings: map[string]any{"poll_options": "Tea & milk\nCoffee"}}
	for _, mime := range mimes {
		req.PlatformMediaIDs = append(req.PlatformMediaIDs, "https://media.example/file")
		req.Media = append(req.Media, MediaItem{MimeType: mime})
	}
	return req
}

func TestInstagramPollGoesOnThePublishedContainer(t *testing.T) {
	for _, tc := range []struct {
		profile string
		mimes   []string
	}{
		{"image_post", []string{"image/jpeg"}},
		{"short_video", []string{"video/mp4"}},
		{"carousel", []string{"image/jpeg", "image/jpeg"}},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			containers := instagramPollServer(t, `{"id":"media-1"}`)
			req := instagramPollRequest(tc.profile, tc.mimes...)
			req.Settings["poll_keep_open"] = true
			result, err := NewInstagramAdapter("", "", "").Publish(t.Context(), "token", "ig-1", req)
			require.NoError(t, err)
			require.Equal(t, "media-1", result.ExternalID)
			require.NotEqual(t, InstagramPublishedWithoutPoll, result.ProviderState)
			last := len(*containers) - 1
			for index, values := range *containers {
				if index != last {
					require.NotContains(t, values, "poll_attachment", "carousel items cannot carry the poll")
					continue
				}
				require.Equal(t, `{"option_a":"Tea & milk","option_b":"Coffee"}`, values["poll_attachment"])
				require.Equal(t, "true", values["is_poll_duration_extended"])
			}
		})
	}
}

func TestInstagramWithoutPollSendsNoPollFields(t *testing.T) {
	containers := instagramPollServer(t, `{"id":"media-1"}`)
	req := instagramPollRequest("image_post", "image/jpeg")
	req.Settings = map[string]any{"poll_keep_open": true}
	_, err := NewInstagramAdapter("", "", "").Publish(t.Context(), "token", "ig-1", req)
	require.NoError(t, err)
	require.NotContains(t, (*containers)[0], "poll_attachment")
	require.NotContains(t, (*containers)[0], "is_poll_duration_extended")
}

func TestInstagramRejectsUnsupportedPollsBeforeSending(t *testing.T) {
	for name, change := range map[string]func(*PublishRequest){
		"story":      func(r *PublishRequest) { r.Profile = "story" },
		"no caption": func(r *PublishRequest) { r.Content = "  " },
		"one option": func(r *PublishRequest) { r.Settings["poll_options"] = "Tea" },
		"five":       func(r *PublishRequest) { r.Settings["poll_options"] = "a\nb\nc\nd\ne" },
		"long":       func(r *PublishRequest) { r.Settings["poll_options"] = "a\n" + strings.Repeat("b", 26) },
	} {
		t.Run(name, func(t *testing.T) {
			containers := instagramPollServer(t, `{"id":"media-1"}`)
			req := instagramPollRequest("image_post", "image/jpeg")
			change(req)
			_, err := NewInstagramAdapter("", "", "").Publish(t.Context(), "token", "ig-1", req)
			require.ErrorContains(t, err, "poll")
			require.Empty(t, *containers)
		})
	}
	containers := instagramPollServer(t, `{"id":"media-1"}`)
	_, err := NewInstagramLoginAdapter("", "", "").Publish(t.Context(), "token", "ig-1", instagramPollRequest("image_post", "image/jpeg"))
	require.Error(t, err)
	require.Empty(t, *containers)
}

// The first accepted checkpoint is the durable record of the write, so it must
// already say that Instagram dropped the poll.
func TestInstagramReportsAPostPublishedWithoutItsPoll(t *testing.T) {
	const response = `{"id":"media-1","caption_add_on_attachment_status":"POLL_CREATION_FAILURE"}`
	t.Run("publish", func(t *testing.T) {
		instagramPollServer(t, response)
		req := instagramPollRequest("image_post", "image/jpeg")
		var accepted []string
		req.SetWriteFence(func(PublishResult) error { return nil }, func(result PublishResult) error {
			if result.SubmissionState == PublishSubmissionAccepted {
				accepted = append(accepted, result.ProviderState)
			}
			return nil
		})
		result, err := NewInstagramAdapter("", "", "").Publish(t.Context(), "token", "ig-1", req)
		require.NoError(t, err)
		require.Equal(t, "media-1", result.ExternalID)
		require.Equal(t, InstagramPublishedWithoutPoll, result.ProviderState)
		require.Equal(t, []string{InstagramPublishedWithoutPoll}, accepted)
	})
	t.Run("resume", func(t *testing.T) {
		instagramPollServer(t, response)
		result, err := NewInstagramAdapter("", "", "").ResumePublish(t.Context(), "token", "ig-1", instagramPollRequest("image_post", "image/jpeg"), "ig1:f:container-1")
		require.NoError(t, err)
		require.Equal(t, PublishSubmissionAccepted, result.SubmissionState)
		require.Equal(t, InstagramPublishedWithoutPoll, result.ProviderState)
	})
}
