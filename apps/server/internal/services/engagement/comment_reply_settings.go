package engagement

import (
	"context"
	"errors"

	"github.com/openpost/backend/internal/services/commentreplies"
	"github.com/uptrace/bun"
)

// checkReplySettings stops a queued reply when its post was switched off, or
// now wants approval. A reply that a person approved still goes out.
func checkReplySettings(ctx context.Context, db bun.IDB, reply AutomationReply) error {
	if !reply.ApprovedAt.IsZero() {
		return nil
	}
	mode, err := commentreplies.Mode(ctx, db, reply.WorkflowID, reply.ItemID)
	if err != nil {
		return err
	}
	if mode == commentreplies.Off || mode == commentreplies.Review {
		return errors.New("the comment reply settings changed before sending")
	}
	return nil
}
