package publisher

import (
	"context"
	"testing"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
	"github.com/openpost/backend/internal/services/lifecycle"
	"github.com/stretchr/testify/require"
)

type refusedThumbnailAdapter struct {
	fakePublisherAdapter
	refused bool
}

func (f *refusedThumbnailAdapter) UploadMediaWithMetadata(context.Context, string, string, platform.UploadMediaRequest) (string, error) {
	return "video-1", nil
}

func (f *refusedThumbnailAdapter) UploadMediaResumable(_ context.Context, _, _ string, _ platform.UploadMediaRequest, state platform.ResumableMediaUploadState, checkpoint platform.MediaUploadCheckpoint) (string, error) {
	state.ProviderMediaID, state.Status = "video-1", platform.MediaUploadUploaded
	state.ThumbnailRejected = f.refused
	for range 2 { // Later steps save progress too.
		if err := checkpoint(state); err != nil {
			return "", err
		}
	}
	return "video-1", nil
}

func TestRefusedYouTubeThumbnailLeavesOneWarning(t *testing.T) {
	for name, want := range map[string]int{"refused": 1, "accepted": 0} {
		t.Run(name, func(t *testing.T) {
			srv := newMediaFixture(t, "youtube", models.ContentProfileShortVideo, `{"privacy":"public","category_id":"22"}`,
				models.MediaAttachment{ID: "video", FilePath: "uploads/video.mp4", MimeType: "video/mp4"})
			id, err := srv.upload(t, &refusedThumbnailAdapter{refused: want == 1})
			require.NoError(t, err)
			require.Equal(t, "video-1", id)

			var events []models.PublicationLifecycleEvent
			require.NoError(t, srv.db.NewSelect().Model(&events).Where("type = ?", lifecycle.EventVideoCoverFailed).Scan(t.Context()))
			require.Len(t, events, want)
			if want == 1 {
				require.Equal(t, "rendition-1", events[0].RenditionID)
				require.Equal(t, lifecycle.StatusFailed, events[0].Status)
			}
		})
	}
}
