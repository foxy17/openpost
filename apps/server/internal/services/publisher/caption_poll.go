package publisher

import (
	"context"

	"github.com/openpost/backend/internal/platform"
	"github.com/openpost/backend/internal/services/lifecycle"
	"github.com/uptrace/bun"
)

// recordCaptionPollFailure warns that a live post is missing its poll. The
// delivery itself succeeded and must not be retried.
func recordCaptionPollFailure(ctx context.Context, tx bun.IDB, plan *deliveryPlan, segmentID string, result platform.PublishResult) error {
	if result.ProviderState != platform.InstagramPublishedWithoutPoll {
		return nil
	}
	_, err := lifecycle.NewService(tx).Record(ctx, lifecycle.EventInput{
		WorkspaceID: plan.publication.WorkspaceID, PublicationID: plan.publication.ID, RenditionID: plan.rendition.ID,
		Type: lifecycle.EventCaptionPollFailed, Status: lifecycle.StatusFailed, Message: "Instagram published the post without its poll",
		Metadata: map[string]any{"platform": plan.rendition.Platform, "segment_id": segmentID},
	})
	return err
}
