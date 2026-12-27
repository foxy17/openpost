package workflows

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/stretchr/testify/require"
)

// scriptedAI answers each prompt by the first matching prefix and keeps every
// prompt it was sent, so tests can prove which calls were paid for.
type scriptedAI struct {
	prompts []string
	answer  func(prompt string) (string, error)
}

func (s *scriptedAI) Generate(_ context.Context, request ai.GenerateRequest) (ai.GenerateResult, error) {
	s.prompts = append(s.prompts, request.UserPrompt)
	text, err := s.answer(request.UserPrompt)
	return ai.GenerateResult{Text: text, Model: "test"}, err
}

func (s *scriptedAI) count(prefix string) int {
	total := 0
	for _, prompt := range s.prompts {
		if strings.HasPrefix(prompt, prefix) {
			total++
		}
	}
	return total
}

// passesOnRound verifies the text written in the given round.
func passesOnRound(round int) *scriptedAI {
	fixes := 0
	return &scriptedAI{answer: func(prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Write"):
			return "draft", nil
		case strings.HasPrefix(prompt, "Round"):
			fixes++
			return fmt.Sprintf("fix-%d", fixes), nil
		case prompt == fmt.Sprintf("Check fix-%d", round):
			return "ok", nil
		default:
			return "fix the ending", nil
		}
	}}
}

type repeatRun struct {
	service *Service
	actor   workspaceaccess.ActorFacts
	drafts  []string
}

func newRepeatRun(t *testing.T, generator ai.Generator) *repeatRun {
	t.Helper()
	fixture := &repeatRun{}
	fixture.service, fixture.actor = workflowTestService(t, actionFunc(func(_ context.Context, input EffectRequest) (EffectResult, error) {
		fixture.drafts = append(fixture.drafts, fmt.Sprint(input.Inputs["text"]))
		return EffectResult{Output: map[string]any{"id": "post", "revision": 1}}, nil
	}))
	fixture.service.SetAI(generator, "test")
	return fixture
}

func (f *repeatRun) start(t *testing.T, steps []Step, mode string) Run {
	t.Helper()
	workflow := saveTestWorkflow(t, f.service, f.actor, steps)
	run, err := f.service.Start(t.Context(), f.actor, "ws", workflow.ID, mode, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	return run
}

// finish works through the queue one job at a time, as after a restart.
func (f *repeatRun) finish(t *testing.T, id string) Run {
	t.Helper()
	for range 60 {
		run, err := f.service.GetRun(t.Context(), f.actor, "ws", id)
		require.NoError(t, err)
		if run.State != StateQueued {
			return run
		}
		runJob(t, f.service, id)
	}
	t.Fatal("the run did not finish")
	return Run{}
}

func roundsOf(run Run, stepID string) []int {
	var rounds []int
	for _, result := range run.Steps {
		if result.StepID == stepID {
			rounds = append(rounds, result.Round)
		}
	}
	return rounds
}

func TestRepeatStopsAtTheFirstPassingRound(t *testing.T) {
	t.Parallel()
	for _, round := range []int{1, 2} {
		t.Run(fmt.Sprintf("round %d", round), func(t *testing.T) {
			t.Parallel()
			model := passesOnRound(round)
			f := newRepeatRun(t, model)
			run := f.finish(t, f.start(t, repeatBlock(nil), ModeLive).ID)
			require.Equal(t, StateSucceeded, run.State, run.Error)
			require.Equal(t, round, model.count("Round"))
			require.Equal(t, []string{fmt.Sprintf("fix-%d after %d rounds, passed true", round, round)}, f.drafts)
			loop := findResult(run.Steps, "loop")
			require.Equal(t, StateSucceeded, loop.State)
			require.NotNil(t, loop.CompletedAt)
			require.EqualValues(t, true, loop.Output["passed"])
			require.Len(t, loop.Output["history"], round)
		})
	}
}

func TestRepeatGivesEachRoundTheLastResultAndFeedback(t *testing.T) {
	t.Parallel()
	model := passesOnRound(2)
	f := newRepeatRun(t, model)
	run := f.finish(t, f.start(t, repeatBlock(nil), ModeLive).ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Equal(t, "Round 1. Last: draft. Notes: ", model.prompts[1])
	require.Equal(t, "Round 2. Last: fix-1. Notes: fix the ending", model.prompts[3])
	require.Equal(t, []int{1, 2}, roundsOf(run, "fix"))
	require.Equal(t, []int{0}, roundsOf(run, "write"))
}

func TestRepeatRunsOutOfRounds(t *testing.T) {
	t.Parallel()
	t.Run("continue", func(t *testing.T) {
		t.Parallel()
		f := newRepeatRun(t, passesOnRound(9))
		run := f.finish(t, f.start(t, repeatBlock(nil), ModeLive).ID)
		require.Equal(t, StateSucceeded, run.State, run.Error)
		require.Equal(t, []string{"fix-3 after 3 rounds, passed false"}, f.drafts)
		require.Equal(t, "rounds", findResult(run.Steps, "loop").Output["stopped_by"])
	})
	t.Run("stop", func(t *testing.T) {
		t.Parallel()
		f := newRepeatRun(t, passesOnRound(9))
		run := f.finish(t, f.start(t, repeatBlock(func(l *Step) { l.Repeat.OnExhausted = RepeatStop }), ModeLive).ID)
		require.Equal(t, StateFailed, run.State)
		require.Equal(t, "Fix, then verify did not pass in 3 rounds", run.Error)
		require.Empty(t, f.drafts)
	})
	t.Run("steps", func(t *testing.T) {
		t.Parallel()
		f := newRepeatRun(t, passesOnRound(9))
		run := f.finish(t, f.start(t, repeatBlock(func(l *Step) {
			l.Repeat.OnExhausted = RepeatRunSteps
			l.Else = []Step{{ID: "warn", Kind: KindDraft, Name: "Warn", Inputs: map[string]Value{"text": literal("Unfixed: {{loop.feedback}}")}}}
		}), ModeLive).ID)
		require.Equal(t, StateSucceeded, run.State, run.Error)
		require.Equal(t, []string{"Unfixed: fix the ending", "fix-3 after 3 rounds, passed false"}, f.drafts)
		require.Equal(t, []int{0}, roundsOf(run, "warn"))
	})
}

func TestRepeatReusesStepsThatNeedNoRedo(t *testing.T) {
	t.Parallel()
	model := passesOnRound(9)
	f := newRepeatRun(t, model)
	steps := repeatBlock(func(l *Step) {
		l.Then[0].RedoWhen = map[string]Value{"left": reference("loop.previous.verify.text"), "operator": literal("contains"), "right": literal("start over")}
	})
	run := f.finish(t, f.start(t, steps, ModeLive).ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Equal(t, 1, model.count("Round"), "a kept script costs nothing")
	require.Equal(t, []string{"fix-1 after 3 rounds, passed false"}, f.drafts)
	require.Equal(t, []int{1, 2, 3}, roundsOf(run, "fix"))
	for _, result := range run.Steps {
		if result.StepID == "fix" {
			require.Equal(t, result.Round > 1, result.Reused)
		}
	}
}

func TestRepeatChecksWithAnAIDecision(t *testing.T) {
	t.Parallel()
	f := newRepeatRun(t, passesOnRound(9))
	var asked []string
	f.service.SetDecisionAI(deciderFunc(func(_ context.Context, request ai.DecisionRequest) (ai.DecisionResult, error) {
		asked = append(asked, request.Input)
		return ai.DecisionResult{Probability: float64(len(asked)) * 0.4}, nil
	}), "judge")
	run := f.finish(t, f.start(t, repeatBlock(func(l *Step) {
		l.Repeat.Check = RepeatCheckAIDecision
		l.Inputs = map[string]Value{"text": reference("fix.text"), "instructions": literal("Is it ready?")}
	}), ModeLive).ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Equal(t, []string{"fix-1", "fix-2"}, asked)
	require.Equal(t, []string{"fix-2 after 2 rounds, passed true"}, f.drafts)
}

func TestRepeatPreviewRunsOneRound(t *testing.T) {
	t.Parallel()
	model := passesOnRound(9)
	f := newRepeatRun(t, model)
	run := f.finish(t, f.start(t, repeatBlock(nil), ModePreview).ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Empty(t, model.prompts)
	require.Empty(t, f.drafts)
	require.Equal(t, []int{1}, roundsOf(run, "fix"))
}

func TestRepeatKeepsEnoughMonthlyCallsToFinish(t *testing.T) {
	t.Parallel()
	model := passesOnRound(9)
	f := newRepeatRun(t, model)
	// Writing takes one call and each round two, so only one round fits.
	f.service.SetAILimits(true, 4)
	run := f.finish(t, f.start(t, repeatBlock(nil), ModeLive).ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Equal(t, 1, model.count("Round"))
	require.Equal(t, "calls", findResult(run.Steps, "loop").Output["stopped_by"])
	require.Equal(t, []string{"fix-1 after 1 rounds, passed false"}, f.drafts)
}

func TestRepeatStopsBeforeResultsGrowTooLarge(t *testing.T) {
	t.Parallel()
	require.Empty(t, sizeStop([]StepResult{{Output: map[string]any{"text": "small"}}}))
	require.Equal(t, repeatStoppedBySize, sizeStop([]StepResult{{Output: map[string]any{"text": strings.Repeat("a", maxRepeatResultBytes)}}}))
}

func TestRetryInsideARepeatPaysOnlyForTheFailedStep(t *testing.T) {
	t.Parallel()
	model := passesOnRound(2)
	working := model.answer
	broken := true
	model.answer = func(prompt string) (string, error) {
		if broken && prompt == "Check fix-2" {
			return "", errors.New("provider unavailable")
		}
		return working(prompt)
	}
	f := newRepeatRun(t, model)
	failed := f.finish(t, f.start(t, repeatBlock(nil), ModeLive).ID)
	require.Equal(t, StateFailed, failed.State)
	require.Equal(t, "verify", failed.CurrentStepID)
	require.Len(t, model.prompts, 5)

	broken = false
	retry, err := f.service.Retry(t.Context(), f.actor, "ws", failed.ID, RetryFromFailedStep)
	require.NoError(t, err)
	run := f.finish(t, retry.ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Len(t, model.prompts, 6, "only the failed check is asked again")
	require.Equal(t, []int{1, 2}, roundsOf(run, "verify"))
	require.Equal(t, []string{"fix-2 after 2 rounds, passed true"}, f.drafts)
}

func TestRetryAfterAFailedCheckKeepsTheRound(t *testing.T) {
	t.Parallel()
	model := passesOnRound(9)
	f := newRepeatRun(t, model)
	broken := true
	f.service.SetDecisionAI(deciderFunc(func(context.Context, ai.DecisionRequest) (ai.DecisionResult, error) {
		if broken {
			return ai.DecisionResult{}, errors.New("provider unavailable")
		}
		return ai.DecisionResult{Probability: 1}, nil
	}), "judge")
	failed := f.finish(t, f.start(t, repeatBlock(func(l *Step) {
		l.Repeat.Check = RepeatCheckAIDecision
		l.Inputs = map[string]Value{"text": reference("fix.text"), "instructions": literal("Is it ready?")}
	}), ModeLive).ID)
	require.Equal(t, StateFailed, failed.State)
	require.Equal(t, "loop", failed.CurrentStepID)

	broken = false
	calls := len(model.prompts)
	retry, err := f.service.Retry(t.Context(), f.actor, "ws", failed.ID, RetryFromFailedStep)
	require.NoError(t, err)
	run := f.finish(t, retry.ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Len(t, model.prompts, calls, "the body is not run again")
	require.Equal(t, []string{"fix-1 after 1 rounds, passed true"}, f.drafts)
}

func TestRetryCannotRepeatACheckThatRanOutOfRounds(t *testing.T) {
	t.Parallel()
	f := newRepeatRun(t, passesOnRound(9))
	failed := f.finish(t, f.start(t, repeatBlock(func(l *Step) { l.Repeat.OnExhausted = RepeatStop }), ModeLive).ID)
	require.Equal(t, StateFailed, failed.State)
	_, err := f.service.Retry(t.Context(), f.actor, "ws", failed.ID, RetryFromFailedStep)
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorContains(t, err, "run the workflow again")
	_, err = f.service.Retry(t.Context(), f.actor, "ws", failed.ID, RetryFromStart)
	require.NoError(t, err)
}

func TestRetryAsksTheSameCheckAgain(t *testing.T) {
	t.Parallel()
	f := newRepeatRun(t, passesOnRound(9))
	var asked []string
	f.service.SetDecisionAI(deciderFunc(func(_ context.Context, request ai.DecisionRequest) (ai.DecisionResult, error) {
		asked = append(asked, request.Input)
		if len(asked) == 1 {
			return ai.DecisionResult{}, errors.New("provider unavailable")
		}
		return ai.DecisionResult{Probability: 1}, nil
	}), "judge")
	failed := f.finish(t, f.start(t, repeatBlock(func(l *Step) {
		l.Repeat.Check = RepeatCheckAIDecision
		l.Inputs = map[string]Value{"text": literal("Last notes: {{loop.feedback}}"), "instructions": literal("Is it ready?"), "feedback": reference("verify.text")}
	}), ModeLive).ID)
	require.Equal(t, StateFailed, failed.State)
	retry, err := f.service.Retry(t.Context(), f.actor, "ws", failed.ID, RetryFromFailedStep)
	require.NoError(t, err)
	run := f.finish(t, retry.ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Equal(t, []string{"Last notes: ", "Last notes: "}, asked)
}

func TestRepeatRunsOnlyTheBranchItTakesThisRound(t *testing.T) {
	t.Parallel()
	f := newRepeatRun(t, passesOnRound(2))
	run := f.finish(t, f.start(t, repeatBlock(func(l *Step) {
		l.Then = append(l.Then, Step{
			ID: "first", Kind: KindCondition, Name: "First round", Inputs: map[string]Value{"left": reference("loop.round"), "operator": literal("equals"), "right": literal(1)},
			Then: []Step{codeStep("only_first", "return {}", nil)},
		})
	}), ModeLive).ID)
	require.Equal(t, StateSucceeded, run.State, run.Error)
	require.Equal(t, []int{1, 2}, roundsOf(run, "first"))
	require.Equal(t, []int{1}, roundsOf(run, "only_first"))
}

func TestCancelInsideARepeatStopsTheNextStep(t *testing.T) {
	t.Parallel()
	model := passesOnRound(9)
	f := newRepeatRun(t, model)
	run := f.start(t, repeatBlock(nil), ModeLive)
	for range 3 {
		runJob(t, f.service, run.ID)
	}
	active, err := f.service.GetRun(t.Context(), f.actor, "ws", run.ID)
	require.NoError(t, err)
	_, err = f.service.Cancel(t.Context(), f.actor, "ws", run.ID, active.Revision)
	require.NoError(t, err)
	calls := len(model.prompts)
	runJob(t, f.service, run.ID)
	require.Len(t, model.prompts, calls)
	require.Empty(t, f.drafts)
}

func TestRunSummariesReportTheRound(t *testing.T) {
	t.Parallel()
	f := newRepeatRun(t, passesOnRound(2))
	f.finish(t, f.start(t, repeatBlock(nil), ModeLive).ID)
	summaries, err := f.service.RunSummaries(t.Context(), f.actor, "ws", "")
	require.NoError(t, err)
	var rounds []int
	for _, step := range summaries[0].Steps {
		if step.StepID == "fix" {
			rounds = append(rounds, step.Round)
		}
	}
	require.Equal(t, []int{1, 2}, rounds)
}
