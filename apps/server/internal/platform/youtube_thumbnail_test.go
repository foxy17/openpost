package platform

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A refused thumbnail must not undo a live video or skip the steps after it.
func TestYouTubeRefusedThumbnailKeepsTheVideoAndLaterSteps(t *testing.T) {
	originalClient := httpClient
	t.Cleanup(func() { httpClient = originalClient })
	thumbnails, playlists := 0, 0
	httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/videos"):
			return jsonResponse(req, `{"items":[{"id":"video-1","status":{"uploadStatus":"processed"},"processingDetails":{"processingStatus":"succeeded"}}]}`), nil
		case strings.HasSuffix(req.URL.Path, "/thumbnails/set"):
			thumbnails++
			return jsonResponseWithStatus(req, http.StatusForbidden, `{"error":{"errors":[{"domain":"youtube.thumbnail","reason":"forbidden"}]}}`), nil
		case strings.HasSuffix(req.URL.Path, "/playlistItems") && req.Method == http.MethodGet:
			return jsonResponse(req, `{"items":[]}`), nil
		case strings.HasSuffix(req.URL.Path, "/playlistItems"):
			playlists++
			return jsonResponse(req, `{"id":"item-1"}`), nil
		}
		t.Errorf("unexpected request %s %s", req.Method, req.URL)
		return nil, errors.New("unexpected request")
	})}

	saved := ResumableMediaUploadState{ProviderMediaID: "video-1", TotalBytes: 10, Status: MediaUploadUploaded}
	upload := func() (string, error) {
		return NewYouTubeAdapter("client", "secret", "https://app.example/callback").UploadMediaResumable(t.Context(), "token", "channel-1", UploadMediaRequest{
			Profile: "short_video", MimeType: "video/mp4", Size: 10, Title: "Short",
			Settings:          map[string]any{"privacy": "public", "category_id": "22", "playlist_id": "playlist-1"},
			OpenReaderAt:      func(int64) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(make([]byte, 10))), nil },
			ThumbnailMimeType: "image/jpeg", ThumbnailReader: strings.NewReader("cover"),
		}, saved, func(next ResumableMediaUploadState) error { saved = next; return nil })
	}
	for range 2 { // A resumed upload must not ask YouTube again.
		id, err := upload()
		require.NoError(t, err)
		require.Equal(t, "video-1", id)
		require.True(t, saved.ThumbnailRejected)
		require.Equal(t, 1, thumbnails)
		require.Equal(t, 1, playlists)
	}
}

func TestYouTubeThumbnailErrorsAreNotAllPhoneVerification(t *testing.T) {
	originalClient := httpClient
	t.Cleanup(func() { httpClient = originalClient })
	for status, reason := range map[int]string{http.StatusBadRequest: "invalidImage", http.StatusTooManyRequests: "uploadRateLimitExceeded"} {
		httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return jsonResponseWithStatus(req, status, `{"error":{"errors":[{"domain":"youtube.thumbnail","reason":"`+reason+`"}]}}`), nil
		})}
		err := NewYouTubeAdapter("client", "secret", "https://app.example/callback").setYouTubeThumbnail(t.Context(), "token", "video-1", UploadMediaRequest{ThumbnailReader: strings.NewReader("cover")})
		require.Error(t, err)
		var providerErr *HTTPError
		if errors.As(err, &providerErr) {
			require.NotEqual(t, "youtube:thumbnail_channel_verification_required", providerErr.Code, reason)
		}
	}
}
