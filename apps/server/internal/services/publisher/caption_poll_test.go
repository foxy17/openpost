package publisher

import (
	"context"
	"testing"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
	"github.com/openpost/backend/internal/services/lifecycle"
	"github.com/openpost/backend/internal/testdb"
	"github.com/stretchr/testify/require"
)

type captionPollAdapter struct {
	fakePublisherAdapter
	state string
}

func (f *captionPollAdapter) Publish(_ context.Context, _, _ string, req *platform.PublishRequest) (platform.PublishResult, error) {
	f.publishCalls++
	if err := req.BeginWrite(platform.PublishResult{ProviderState: "publish_media", RetrySafety: platform.PublishRetryNever}); err != nil {
		return platform.PublishResult{}, err
	}
	result := platform.AcceptedPublishResult("media-1")
	result.ProviderState = f.state
	return result, req.Checkpoint(result)
}

func TestPostPublishedWithoutItsPollKeepsAWarning(t *testing.T) {
	for state, warnings := range map[string]int{platform.InstagramPublishedWithoutPoll: 1, "publish_media": 0} {
		t.Run(state, func(t *testing.T) {
			ctx := t.Context()
			adapter := &captionPollAdapter{state: state}
			srv := newProviderLifecycleTestServer(t, testdb.New(t), adapter, "instagram", models.ContentProfileShortVideo, "instagram_basic instagram_content_publish pages_show_list pages_read_engagement business_management instagram_manage_comments instagram_manage_insights")
			srv.service.SetStorage(&fakePublisherStorage{body: "clip"})
			srv.service.SetPublicMediaURL("https://media.example")
			for _, row := range []any{
				&models.MediaAttachment{ID: "video", WorkspaceID: "ws-1", MimeType: "video/mp4", FilePath: "clip.mp4", FileHash: "video"},
				&models.PublicationSegment{ID: "source", PublicationID: "publication-1", Body: "Tea or coffee?"},
				&models.RenditionSegment{ID: "output", RenditionID: "rendition-1", PublicationSegmentID: "source", Body: "Tea or coffee?", Status: models.RenditionStatusReady},
				&models.RenditionSegmentMedia{RenditionSegmentID: "output", MediaID: "video", Role: "attachment"},
			} {
				_, err := srv.db.NewInsert().Model(row).Exec(ctx)
				require.NoError(t, err)
			}
			_, err := srv.db.NewUpdate().Model((*models.Rendition)(nil)).Set("output_profile = ?", "instagram.reel").Set("target_key = ?", "instagram").Where("id = ?", "rendition-1").Exec(ctx)
			require.NoError(t, err)
			require.NoError(t, srv.publishPublication(t))
			require.Equal(t, 1, adapter.publishCalls)

			found := 0
			for _, event := range srv.lifecycleEvents(t) {
				if event.Type == lifecycle.EventCaptionPollFailed {
					found++
					require.Equal(t, lifecycle.StatusFailed, event.Status)
					require.Equal(t, "rendition-1", event.RenditionID)
				}
			}
			require.Equal(t, warnings, found)
			var rendition models.Rendition
			require.NoError(t, srv.db.NewSelect().Model(&rendition).Where("id = ?", "rendition-1").Scan(ctx))
			require.Equal(t, models.RenditionStatusPublished, rendition.Status)
		})
	}
}
