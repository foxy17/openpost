package scratchpad

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/openpost/backend/internal/idempotency"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/uptrace/bun"
)

// MaxKeepDays is the longest a workflow may keep its ideas before deleting them.
const MaxKeepDays = 365

// WorkflowOrigin names the workflow step that saves an idea, and for how many
// days that step keeps its ideas. Zero keeps them for good.
type WorkflowOrigin struct {
	RunID, StepID string
	KeepDays      int
}

// CreateFromWorkflow saves one idea for a receipt. A replay returns the same
// idea and changes nothing.
func (s *Service) CreateFromWorkflow(ctx context.Context, actor workspaceaccess.ActorFacts, receipt idempotency.Request, in ScratchpadInput, origin WorkflowOrigin) (string, error) {
	id := uuid.NewString()
	if in.ExpectedRevision != 0 || origin.KeepDays < 0 || origin.KeepDays > MaxKeepDays {
		return "", ErrInvalid
	}
	if err := in.validate(id); err != nil {
		return "", err
	}
	return idempotency.Create(ctx, s.db, receipt, in, func(ctx context.Context, tx bun.Tx) (string, error) {
		if err := authorize(ctx, tx, actor, in.WorkspaceID); err != nil {
			return "", err
		}
		if err := insert(ctx, tx, id, in); err != nil {
			return "", err
		}
		return id, limitWorkflowIdeas(ctx, tx, in.WorkspaceID, id, origin)
	})
}

// limitWorkflowIdeas records which step saved an idea and gives everything that
// step has saved the same limit, counted from the day each idea was saved.
// Ideas people wrote have no workflow, so they are never included.
func limitWorkflowIdeas(ctx context.Context, tx bun.Tx, workspaceID, id string, origin WorkflowOrigin) error {
	// One run at a time, so the last run to finish decides for every idea.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('workflow-ideas:' || workflow_id || ':' || ?, 0))
    FROM workflow_runs WHERE id=? AND workspace_id=?`, origin.StepID, origin.RunID, workspaceID); err != nil {
		return fmt.Errorf("wait for the workflow's other ideas: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scratchpad_items SET workflow_step_id=?,
    workflow_id=(SELECT workflow_id FROM workflow_runs WHERE id=? AND workspace_id=?)
    WHERE id=?`, origin.StepID, origin.RunID, workspaceID, id); err != nil {
		return fmt.Errorf("record the idea's workflow: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scratchpad_items AS i SET delete_at=i.created_at+make_interval(days=>NULLIF(?,0))
    FROM scratchpad_items AS saved
    WHERE saved.id=? AND i.workspace_id=? AND (i.id=saved.id OR (i.workflow_id=saved.workflow_id AND i.workflow_step_id=saved.workflow_step_id))`,
		origin.KeepDays, id, workspaceID); err != nil {
		return fmt.Errorf("limit the workflow's ideas: %w", err)
	}
	return nil
}

// DeleteExpired removes the ideas whose workflow asked for them to be deleted by now.
func DeleteExpired(ctx context.Context, db bun.IDB) (int64, error) {
	result, err := db.ExecContext(ctx, "DELETE FROM scratchpad_items WHERE delete_at <= CURRENT_TIMESTAMP")
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
