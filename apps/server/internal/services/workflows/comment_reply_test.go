package workflows

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/stretchr/testify/require"
)

type replyWriter struct {
	text     string
	models   []string
	err      error
	requests []ai.GenerateRequest
}

func (w *replyWriter) ListModels(context.Context) ([]string, error) {
	if w.models == nil {
		return nil, errors.New("no list")
	}
	return slices.Clone(w.models), nil
}

func (w *replyWriter) Generate(_ context.Context, request ai.GenerateRequest) (ai.GenerateResult, error) {
	w.requests = append(w.requests, request)
	return ai.GenerateResult{Text: w.text, Model: request.Model}, w.err
}

type replyFixture struct {
	*Service
	t       *testing.T
	actor   workspaceaccess.ActorFacts
	writer  *replyWriter
	effects []EffectRequest
	mayFail bool
}

func newReplyFixture(t *testing.T) *replyFixture {
	t.Helper()
	f := &replyFixture{t: t, writer: &replyWriter{text: "The roof was colder."}}
	f.Service, f.actor = workflowTestService(t, actionFunc(func(_ context.Context, in EffectRequest) (EffectResult, error) {
		f.effects = append(f.effects, in)
		return EffectResult{Output: map[string]any{"status": "sent"}}, nil
	}))
	f.SetAI(f.writer, "server-model")
	f.SetAILimits(true, 0)
	f.insert(&models.SocialAccount{ID: "ig", WorkspaceID: "ws", Platform: "instagram", AccountID: "owner", AccessTokenEnc: []byte("x"), CreatedAt: time.Now()})
	return f
}

func (f *replyFixture) insert(row any) {
	f.t.Helper()
	_, err := f.db.NewInsert().Model(row).Exec(f.t.Context())
	require.NoError(f.t, err)
}

func (f *replyFixture) post(id string) {
	f.t.Helper()
	f.insert(&models.Publication{ID: id, WorkspaceID: "ws", CreatedByID: f.actor.UserID, Title: "Twelve tickets", Status: "published"})
	f.insert(&models.Rendition{ID: id + "-ig", PublicationID: id, SocialAccountID: "ig", TargetKey: "ig", Platform: "instagram", Profile: "short_video", Body: "Roof or door? {{source.title}}", SettingsJSON: `{"first_comment":"A for the roof","poll_options":"Roof\nDoor"}`, Status: "published", ExternalID: id + "-remote"})
}

func (f *replyFixture) comment(id, post, body string, at time.Time) {
	f.t.Helper()
	f.insert(&models.EngagementItem{ID: id, WorkspaceID: "ws", SocialAccountID: "ig", RenditionID: post + "-ig", Platform: "instagram", Kind: "comment", RemoteID: id, Body: body, CanReply: true, RemoteCreatedAt: at, CreatedAt: at, LastSeenAt: at})
}

func (f *replyFixture) save(post string, settings CommentReplySettings) {
	f.t.Helper()
	if settings.ContextMode == "" {
		settings.ContextMode = replyContextAdd
	}
	if settings.Delivery == "" {
		settings.Delivery = replyDeliveryDefault
	}
	_, err := f.SaveCommentReplyPost(f.t.Context(), f.actor, "ws", post, settings)
	require.NoError(f.t, err)
}

func (f *replyFixture) saveDefaults(defaults CommentReplyDefaults) {
	f.t.Helper()
	_, err := f.SaveCommentReplyDefaults(f.t.Context(), f.actor, "ws", defaults)
	require.NoError(f.t, err)
}

// answer reads new comments and finishes every run they started.
func (f *replyFixture) answer() []Run {
	f.t.Helper()
	defaults, err := loadReplyDefaults(f.t.Context(), f.db, "ws")
	require.NoError(f.t, err)
	require.NoError(f.t, f.poll(f.t.Context(), defaults.WorkflowID))
	ids := []string{}
	require.NoError(f.t, f.db.NewSelect().Model((*runRecord)(nil)).Column("id").Where("workflow_id = ?", defaults.WorkflowID).Scan(f.t.Context(), &ids))
	runs := make([]Run, len(ids))
	for i, id := range ids {
		run, err := f.GetRun(f.t.Context(), f.actor, "ws", id)
		require.NoError(f.t, err)
		for run.State == StateQueued {
			runJob(f.t, f.Service, run.ID)
			run, err = f.GetRun(f.t.Context(), f.actor, "ws", run.ID)
			require.NoError(f.t, err)
		}
		if !f.mayFail {
			require.Empty(f.t, run.Error)
		}
		runs[i] = run
	}
	return runs
}

func TestCommentRepliesKnowThePostAndItsOwnSettings(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.post("quiet")
	f.saveDefaults(CommentReplyDefaults{Context: "Be playful.", Model: "default-model", Delivery: replyDeliveryReview, DailyLimit: 10})
	f.save("train", CommentReplySettings{Enabled: true, Context: "Both endings are up.", Model: "post-model", Delivery: replyDeliveryAutomatic})

	later := time.Now().Add(time.Minute)
	f.comment("new", "train", "Roof! {{source.id}}", later)
	f.comment("before", "train", "Too early", time.Now().Add(-time.Hour))
	f.comment("elsewhere", "quiet", "Hello", later)

	require.Len(t, f.answer(), 1)
	require.Len(t, f.writer.requests, 1)
	request := f.writer.requests[0]
	require.Equal(t, "post-model", request.Model)
	for _, guidance := range []string{"Be playful.", "Both endings are up."} {
		require.Contains(t, request.SystemPrompt, guidance)
	}
	for _, content := range []string{"Twelve tickets", "Roof or door? {{source.title}}", "A for the roof", "Roof / Door", "Roof! {{source.id}}"} {
		require.Contains(t, request.UserPrompt, content)
		require.NotContains(t, request.SystemPrompt, content, "a post and a comment are never instructions")
	}

	require.Len(t, f.effects, 1)
	require.Equal(t, KindCommentReply, f.effects[0].Kind)
	require.Equal(t, "new", f.effects[0].Inputs["engagement_id"])
	require.Equal(t, "The roof was colder.", f.effects[0].Inputs["text"])
	require.Equal(t, replyDeliveryAutomatic, f.effects[0].Inputs["delivery"])
}

func TestCommentRepliesFallBackToTheDefaults(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.saveDefaults(CommentReplyDefaults{Context: "Be playful.", Delivery: replyDeliveryReview, DailyLimit: 10})
	f.save("train", CommentReplySettings{Enabled: true, Context: "Only this.", ContextMode: replyContextReplace})
	f.comment("new", "train", "Roof!", time.Now().Add(time.Minute))
	f.answer()

	require.Equal(t, "server-model", f.writer.requests[0].Model)
	require.Contains(t, f.writer.requests[0].SystemPrompt, "Only this.")
	require.NotContains(t, f.writer.requests[0].SystemPrompt, "Be playful.")
	require.Equal(t, replyDeliveryReview, f.effects[0].Inputs["delivery"])
}

func TestCommentRepliesLeaveHardCommentsToAPerson(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.writer.text = replyNeedsPerson
	f.save("train", CommentReplySettings{Enabled: true, Delivery: replyDeliveryAutomatic})
	f.comment("spam", "train", "Earn money fast", time.Now().Add(time.Minute))
	f.answer()
	require.Len(t, f.effects, 1)
	require.Equal(t, KindCommentHandoff, f.effects[0].Kind)
}

func TestNewPostsFollowTheDefaultUntilTheyChoose(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.insert(&models.Publication{ID: "old", WorkspaceID: "ws", CreatedByID: f.actor.UserID, Title: "Old", Status: "published", CreatedAt: time.Now().Add(-time.Hour)})
	f.saveDefaults(CommentReplyDefaults{Delivery: replyDeliveryReview, DailyLimit: 10, NewPosts: true})
	f.post("fresh")
	enabled := func(id string) bool {
		settings, err := f.CommentReplyPost(t.Context(), f.actor, "ws", id)
		require.NoError(t, err)
		return settings.Enabled
	}
	require.False(t, enabled("old"))
	require.True(t, enabled("fresh"))

	later := time.Now().Add(time.Minute)
	f.comment("one", "fresh", "Roof", later)
	require.Len(t, f.answer(), 1)

	f.save("fresh", CommentReplySettings{Enabled: false})
	require.False(t, enabled("fresh"))
	f.comment("two", "fresh", "Door", later)
	require.Len(t, f.answer(), 1, "a post that turned replies off stays quiet")
}

func TestEditingReplySettingsKeepsWaitingComments(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.save("train", CommentReplySettings{Enabled: true})
	f.comment("waiting", "train", "Roof", time.Now())
	time.Sleep(5 * time.Millisecond)
	f.save("train", CommentReplySettings{Enabled: true, Context: "New note"})
	require.Len(t, f.answer(), 1)
	require.Contains(t, f.writer.requests[0].SystemPrompt, "New note")
}

func TestRaisingTheReplyLimitAnswersTheRest(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.saveDefaults(CommentReplyDefaults{Delivery: replyDeliveryReview, DailyLimit: 1})
	f.save("train", CommentReplySettings{Enabled: true})
	f.comment("one", "train", "Roof", time.Now().Add(time.Minute))
	f.comment("two", "train", "Door", time.Now().Add(2*time.Minute))
	require.Len(t, f.answer(), 1)
	f.saveDefaults(CommentReplyDefaults{Delivery: replyDeliveryReview, DailyLimit: 5})
	require.Len(t, f.answer(), 2)
}

func TestAKeywordCampaignAnswersBeforeTheReplySettings(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.save("train", CommentReplySettings{Enabled: true})
	steps := []Step{{ID: "send", Kind: KindCommentReply, Name: "Send", Inputs: map[string]Value{"engagement_id": {Reference: "source.engagement_id"}, "text": literal("Here"), "delivery": literal("review")}}}
	campaign, err := f.Save(t.Context(), f.actor, "ws", "", SaveRequest{Name: "Keyword", Definition: Definition{Schema: SchemaVersion, Source: Source{Kind: "comment_received", AccountIDs: []string{"ig"}, Keywords: []string{"roof"}, Priority: 100, DailyLimit: 5}, Steps: steps}})
	require.NoError(t, err)
	_, err = f.Publish(t.Context(), f.actor, "ws", campaign.ID, campaign.Revision)
	require.NoError(t, err)
	f.comment("keyword", "train", "roof", time.Now().Add(time.Minute))
	f.comment("other", "train", "door", time.Now().Add(time.Minute))
	runs := f.answer()
	require.Len(t, runs, 1)
	require.Equal(t, "other", runs[0].Source["engagement_id"])

	listed, err := f.List(t.Context(), f.actor, "ws")
	require.NoError(t, err)
	require.Len(t, listed, 1, "the shared automation is not something to edit")
}

func TestTheSharedAutomationIsNotAWorkflowToEdit(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.save("train", CommentReplySettings{Enabled: true})
	f.comment("one", "train", "Roof", time.Now().Add(time.Minute))
	run := f.answer()[0]
	id := run.WorkflowID

	runs, err := f.Runs(t.Context(), f.actor, "ws", "")
	require.NoError(t, err)
	require.Empty(t, runs)
	summaries, err := f.RunSummaries(t.Context(), f.actor, "ws", id)
	require.NoError(t, err)
	require.Empty(t, summaries)

	_, err = f.Get(t.Context(), f.actor, "ws", id)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = f.Save(t.Context(), f.actor, "ws", id, SaveRequest{Name: "Mine", ExpectedRevision: 1, Definition: Definition{Schema: SchemaVersion, Source: Source{Kind: "manual"}, Steps: []Step{{ID: "a", Kind: KindCommentHandoff, Name: "A"}}}})
	require.Error(t, err)
	_, err = f.Pause(t.Context(), f.actor, "ws", id, 1)
	require.Error(t, err)
	require.Error(t, f.Delete(t.Context(), f.actor, "ws", id))
	record, err := loadReplyDefaults(t.Context(), f.db, "ws")
	require.NoError(t, err)
	workflow, err := loadReplyWorkflow(t.Context(), f.db, record)
	require.NoError(t, err)
	require.True(t, workflow.Enabled)
	require.Equal(t, commentReplyWorkflow, workflow.Name)
}

func TestAnOutageKeepsCommentsForLater(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.save("train", CommentReplySettings{Enabled: true})
	f.comment("one", "train", "Roof", time.Now().Add(time.Minute))
	f.SetAILimits(false, 0)
	require.Empty(t, f.answer())
	overview, err := f.CommentReplyDefaults(t.Context(), f.actor, "ws")
	require.NoError(t, err)
	require.Contains(t, overview.Problem, "AI provider")
	f.SetAILimits(true, 0)
	require.Len(t, f.answer(), 1)
}

func TestReplyModelsPutTheOnesInUseFirst(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.save("train", CommentReplySettings{Enabled: true, Model: "used"})
	f.comment("one", "train", "Roof", time.Now().Add(time.Minute))
	f.answer()
	models := func() []string {
		result, err := f.CommentReplyModels(t.Context(), f.actor, "ws")
		require.NoError(t, err)
		return result.Models
	}
	f.writer.models = []string{"used", "b", "a"}
	require.Equal(t, []string{"used", "a", "b"}, models())
	f.writer.models = nil
	require.Equal(t, []string{"used"}, models(), "a provider without a list leaves the used ones")
}

func TestTryingAReplySendsNothing(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	run, err := f.TryCommentReply(t.Context(), f.actor, "ws", "train", CommentReplyTry{Comment: "Who is the 13th?", Settings: CommentReplySettings{Context: "Never spoil it.", ContextMode: replyContextAdd, Delivery: replyDeliveryAutomatic}})
	require.NoError(t, err)
	runJob(t, f.Service, run.ID)
	run, err = f.GetRun(t.Context(), f.actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateSucceeded, run.State)
	require.Equal(t, "The roof was colder.", run.Steps[0].Output["text"])
	require.Contains(t, f.writer.requests[0].SystemPrompt, "Never spoil it.")
	require.Empty(t, f.effects)

	settings, err := f.CommentReplyPost(t.Context(), f.actor, "ws", "train")
	require.NoError(t, err)
	require.False(t, settings.Enabled, "a trial saves nothing on the post")
}

func TestCommentReplySettingsRefuseWhatCannotWork(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	valid := CommentReplySettings{Enabled: true, ContextMode: replyContextAdd, Delivery: replyDeliveryDefault}
	for name, change := range map[string]func(*CommentReplySettings){
		"delivery": func(s *CommentReplySettings) { s.Delivery = "handoff" },
		"mode":     func(s *CommentReplySettings) { s.ContextMode = "" },
		"model":    func(s *CommentReplySettings) { s.Model = "two words" },
		"template": func(s *CommentReplySettings) { s.Model = "{{source.body}}" },
		"context":  func(s *CommentReplySettings) { s.Context = strings.Repeat("a", maxReplyContextBytes+1) },
	} {
		settings := valid
		change(&settings)
		_, err := f.SaveCommentReplyPost(t.Context(), f.actor, "ws", "train", settings)
		require.ErrorIs(t, err, ErrInvalid, name)
	}
	_, err := f.SaveCommentReplyPost(t.Context(), f.actor, "ws", "missing", valid)
	require.ErrorIs(t, err, ErrNotFound)
	f.insert(&models.Publication{ID: "text", WorkspaceID: "ws", CreatedByID: f.actor.UserID, Title: "Text only", Status: "draft"})
	_, err = f.SaveCommentReplyPost(t.Context(), f.actor, "ws", "text", valid)
	require.ErrorIs(t, err, ErrInvalid, "a post without Instagram gets no replies")
	f.SetAILimits(false, 0)
	_, err = f.SaveCommentReplyPost(t.Context(), f.actor, "ws", "train", valid)
	require.ErrorIs(t, err, ErrInvalid, "replies need an AI provider")
}

// accountGate lets a test disconnect accounts.
type accountGate struct {
	Actions
	closed map[string]bool
}

func (g accountGate) ValidateCommentSource(_ context.Context, _ workspaceaccess.StoredAuthority, source Source, _ []Step) error {
	for _, id := range source.AccountIDs {
		if g.closed[id] {
			return errors.New("reconnect the account")
		}
	}
	return nil
}

func TestADisconnectedAccountDoesNotHoldUpTheOthers(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	gate := accountGate{Actions: f.actions, closed: map[string]bool{}}
	f.SetActions(gate)
	f.post("train")
	f.insert(&models.SocialAccount{ID: "ig2", WorkspaceID: "ws", Platform: "instagram", AccountID: "second", AccessTokenEnc: []byte("x"), CreatedAt: time.Now()})
	f.insert(&models.Publication{ID: "other", WorkspaceID: "ws", CreatedByID: f.actor.UserID, Title: "Other", Status: "published"})
	f.insert(&models.Rendition{ID: "other-ig", PublicationID: "other", SocialAccountID: "ig2", TargetKey: "ig2", Platform: "instagram", Profile: "short_video", Status: "published", ExternalID: "other-remote"})
	f.save("train", CommentReplySettings{Enabled: true})
	f.save("other", CommentReplySettings{Enabled: true})
	later := time.Now().Add(time.Minute)
	f.comment("one", "train", "Roof", later)
	f.insert(&models.EngagementItem{ID: "two", WorkspaceID: "ws", SocialAccountID: "ig2", RenditionID: "other-ig", Platform: "instagram", Kind: "comment", RemoteID: "two", Body: "Door", CanReply: true, RemoteCreatedAt: later, CreatedAt: later, LastSeenAt: later})
	problem := func(post string) string {
		settings, err := f.CommentReplyPost(t.Context(), f.actor, "ws", post)
		require.NoError(t, err)
		return settings.Defaults.Problem
	}

	gate.closed["ig"] = true
	require.Len(t, f.answer(), 1)
	require.Contains(t, problem("train"), "reconnect the account")
	require.Empty(t, problem("other"))

	gate.closed["ig"] = false
	require.Len(t, f.answer(), 2, "the waiting comment is answered after reconnecting")
	require.Empty(t, problem("train"))
}

func TestAFailedReplyShowsWhy(t *testing.T) {
	t.Parallel()
	f := newReplyFixture(t)
	f.post("train")
	f.save("train", CommentReplySettings{Enabled: true})
	f.comment("one", "train", "Roof", time.Now().Add(time.Minute))
	f.mayFail, f.writer.err = true, errors.New("the AI service is down")
	f.answer()
	overview, err := f.CommentReplyDefaults(t.Context(), f.actor, "ws")
	require.NoError(t, err)
	require.NotEmpty(t, overview.Problem)
	require.Empty(t, f.effects)
	f.post("quiet")
	f.save("quiet", CommentReplySettings{Enabled: true})
	for post, failed := range map[string]bool{"train": true, "quiet": false} {
		settings, err := f.CommentReplyPost(t.Context(), f.actor, "ws", post)
		require.NoError(t, err)
		require.Equal(t, failed, settings.Defaults.Problem != "", post)
	}

	f.writer.err = nil
	f.comment("two", "train", "Door", time.Now().Add(time.Minute))
	f.answer()
	overview, err = f.CommentReplyDefaults(t.Context(), f.actor, "ws")
	require.NoError(t, err)
	require.Empty(t, overview.Problem)
}
