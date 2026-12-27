package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/services/scratchpad"
	"github.com/openpost/backend/internal/services/workflows"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/stretchr/testify/require"
)

func TestWorkflowSavesOneVideoIdeaPerRunAndStep(t *testing.T) {
	t.Parallel()
	db := workflowHandlerDB(t)
	actions := newTestWorkflowActions(NewPublicationHandler(db, workflowSession{}, nil))
	input := workflows.EffectRequest{Kind: workflows.KindSaveIdea, Inputs: map[string]any{
		"title": " Lighthouse ", "text": "A keeper finds a second light.", "planned_date": "2027-01-05", "source_url": "https://example.com/story",
	}, Authority: workspaceaccess.StoredAuthority{UserID: "user", WorkspaceID: "ws", OrganizationID: "org", AssuredAt: time.Now().UTC()}, RunID: "run", StepID: "idea", ExpiresAt: time.Now().Add(time.Hour)}
	first, err := actions.Execute(t.Context(), input)
	require.NoError(t, err)
	replay, err := actions.Execute(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, first, replay)

	ideas := scratchpad.New(db)
	owner := workspaceaccess.ActorFacts{UserID: "user"}
	page, err := ideas.ListPlanned(t.Context(), owner, "ws", "", "", "", 0, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	idea := page.Items[0]
	require.Equal(t, scratchpad.KindVideo, idea.Kind)
	require.Equal(t, "Lighthouse\n\nA keeper finds a second light.", idea.Text)
	require.Empty(t, idea.DraftText, "an idea must not be ready to post")
	require.Equal(t, "2027-01-05", idea.PlannedDate)
	require.Equal(t, "https://example.com/story", idea.SourceURL)
	require.Equal(t, map[string]any{
		"id": idea.ID, "type": "video", "title": "Lighthouse", "text": "A keeper finds a second light.", "url": "/ideas#scratch-" + idea.ID,
	}, first.Output)
	posts, err := db.NewSelect().Model((*models.Publication)(nil)).Count(t.Context())
	require.NoError(t, err)
	require.Zero(t, posts)

	input.StepID, input.Inputs = "note", map[string]any{"text": "Just a note", "type": "note"}
	note, err := actions.Execute(t.Context(), input)
	require.NoError(t, err)
	saved, err := ideas.Get(t.Context(), owner, "ws", note.Output["id"].(string))
	require.NoError(t, err)
	require.Equal(t, scratchpad.KindNote, saved.Kind)
	require.Equal(t, "Just a note", saved.Text)

	input.StepID, input.Inputs = "long", map[string]any{"text": strings.Repeat("a", 50001)}
	_, err = actions.Execute(t.Context(), input)
	require.ErrorContains(t, err, "50,000 characters")

	input.StepID, input.Inputs = "blank", map[string]any{"title": "Only a title", "text": " "}
	_, err = actions.Execute(t.Context(), input)
	require.ErrorContains(t, err, "enter the idea text")

	_, err = db.NewDelete().Model((*models.WorkspaceMember)(nil)).Where("workspace_id = ?", "ws").Exec(t.Context())
	require.NoError(t, err)
	input.StepID, input.Inputs = "later", map[string]any{"text": "No longer allowed"}
	_, err = actions.Execute(t.Context(), input)
	require.ErrorIs(t, err, workflows.ErrAccess)
}

func TestIdeaKindSurvivesEditsFromOlderClients(t *testing.T) {
	t.Parallel()
	ideas := scratchpad.New(workflowHandlerDB(t))
	owner := workspaceaccess.ActorFacts{UserID: "user"}
	note, err := ideas.Create(t.Context(), owner, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "Plain"})
	require.NoError(t, err)
	require.Equal(t, scratchpad.KindNote, note.Kind)

	video, err := ideas.Create(t.Context(), owner, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "Script", Kind: scratchpad.KindVideo})
	require.NoError(t, err)
	edited, err := ideas.Update(t.Context(), owner, video.ID, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "Better script", ExpectedRevision: video.Revision})
	require.NoError(t, err)
	require.Equal(t, scratchpad.KindVideo, edited.Kind)
	edited, err = ideas.Update(t.Context(), owner, video.ID, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "Better script", Kind: scratchpad.KindNote, ExpectedRevision: edited.Revision})
	require.NoError(t, err)
	require.Equal(t, scratchpad.KindNote, edited.Kind)

	_, err = ideas.Create(t.Context(), owner, scratchpad.ScratchpadInput{WorkspaceID: "ws", Text: "x", Kind: "podcast"})
	require.ErrorIs(t, err, scratchpad.ErrInvalid)
}
