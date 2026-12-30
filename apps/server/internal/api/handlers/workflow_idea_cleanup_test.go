package handlers

import (
	"testing"
	"time"

	"github.com/openpost/backend/internal/services/scratchpad"
	"github.com/openpost/backend/internal/services/workflows"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

func ideaRun(t *testing.T, db *bun.DB, workflowID, runID string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), `INSERT INTO workflows (id,workspace_id,name,draft_json,created_at,updated_at)
    VALUES (?,'ws','Story','{}',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) ON CONFLICT DO NOTHING`, workflowID)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO workflow_runs (id,workflow_id,workspace_id,workflow_name,workflow_revision,mode,state,definition_json,authority_json,source_json,remaining_json,created_at,updated_at)
    VALUES (?,?,'ws','Story',1,'live','running','{}','{}','{}','[]',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) ON CONFLICT DO NOTHING`, runID, workflowID)
	require.NoError(t, err)
}

func TestWorkflowIdeasAreDeletedAfterTheirDays(t *testing.T) {
	t.Parallel()
	db := workflowHandlerDB(t)
	actions := newTestWorkflowActions(NewPublicationHandler(db, workflowSession{}, nil))
	ideas, owner := scratchpad.New(db), workspaceaccess.ActorFacts{UserID: "user"}
	save := func(workflowID, runID, stepID string, days any) string {
		t.Helper()
		ideaRun(t, db, workflowID, runID)
		inputs := map[string]any{"text": runID}
		if days != nil {
			inputs["delete_after_days"] = days
		}
		result, err := actions.Execute(t.Context(), workflows.EffectRequest{Kind: workflows.KindSaveIdea, Inputs: inputs,
			Authority: workspaceaccess.StoredAuthority{UserID: "user", WorkspaceID: "ws", OrganizationID: "org", AssuredAt: time.Now().UTC()},
			RunID:     runID, StepID: stepID, ExpiresAt: time.Now().Add(time.Hour)})
		require.NoError(t, err)
		return result.Output["id"].(string)
	}
	age := func(id string, days int) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), "UPDATE scratchpad_items SET created_at=created_at-make_interval(days=>?) WHERE id=?", days, id)
		require.NoError(t, err)
	}
	get := func(id string) (scratchpad.ScratchpadItem, error) { return ideas.Get(t.Context(), owner, "ws", id) }

	// Saved before the step had a limit, and by others that have none.
	old := save("story", "run-1", "save", nil)
	recent := save("story", "run-2", "save", "")
	otherStep := save("story", "run-3", "keep", nil)
	otherWorkflow := save("news", "run-4", "save", nil)
	note, err := ideas.Create(t.Context(), owner, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "Mine", Kind: scratchpad.KindVideo})
	require.NoError(t, err)
	for _, id := range []string{old, otherStep, otherWorkflow, note.ID} {
		age(id, 5)
	}
	age(recent, 3)
	item, err := get(old)
	require.NoError(t, err)
	require.Nil(t, item.DeleteAt)

	latest := save("story", "run-5", "save", float64(4))
	item, err = get(latest)
	require.NoError(t, err)
	require.Equal(t, item.CreatedAt.Add(4*24*time.Hour), *item.DeleteAt)

	// An edit does not postpone the date.
	item, err = get(old)
	require.NoError(t, err)
	_, err = ideas.Update(t.Context(), owner, old, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "Edited", ExpectedRevision: item.Revision})
	require.NoError(t, err)

	deleted, err := scratchpad.DeleteExpired(t.Context(), db)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	_, err = get(old)
	require.ErrorIs(t, err, scratchpad.ErrNotFound)
	for _, id := range []string{recent, latest, otherStep, otherWorkflow, note.ID} {
		_, err = get(id)
		require.NoError(t, err)
	}

	// Taking the limit away keeps what is left.
	save("story", "run-6", "save", nil)
	item, err = get(recent)
	require.NoError(t, err)
	require.Nil(t, item.DeleteAt)

	// A run that is replayed later does not bring its old limit back.
	require.Equal(t, latest, save("story", "run-5", "save", float64(4)))
	item, err = get(recent)
	require.NoError(t, err)
	require.Nil(t, item.DeleteAt)
}

func TestWorkflowIdeaRefusesAnUnclearLimit(t *testing.T) {
	t.Parallel()
	db := workflowHandlerDB(t)
	actions := newTestWorkflowActions(NewPublicationHandler(db, workflowSession{}, nil))
	for _, days := range []any{float64(0), float64(-1), 1.5, "soon", float64(366)} {
		_, err := actions.Execute(t.Context(), workflows.EffectRequest{Kind: workflows.KindSaveIdea, Inputs: map[string]any{"text": "Script", "delete_after_days": days},
			Authority: workspaceaccess.StoredAuthority{UserID: "user", WorkspaceID: "ws", OrganizationID: "org", AssuredAt: time.Now().UTC()},
			RunID:     "run", StepID: "save", ExpiresAt: time.Now().Add(time.Hour)})
		require.ErrorContains(t, err, "1 to 365 days", days)
	}
	count, err := db.NewSelect().Table("scratchpad_items").Count(t.Context())
	require.NoError(t, err)
	require.Zero(t, count, "nothing is saved without a clear limit")
}
