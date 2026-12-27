package workflows

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/services/aiprices"
	"github.com/stretchr/testify/require"
)

func TestAICallsStoreTheirCost(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	prices := aiprices.New(s.db)
	rates := aiprices.AIModelRates{AITokenRates: aiprices.AITokenRates{Input: 2, Output: 10, CachedInput: new(0.1)}}
	require.NoError(t, prices.SetManual(t.Context(), "priced", rates))
	s.SetAI(generatorFunc(func(_ context.Context, request ai.GenerateRequest) (ai.GenerateResult, error) {
		usage := ai.Usage{InputTokens: 100_000, OutputTokens: 10_000, TotalTokens: 110_000, CachedTokens: 50_000}
		result := ai.GenerateResult{Text: "ok", Model: request.Model, Usage: usage}
		switch request.UserPrompt {
		case "reported":
			result.Usage.CostUSD = new(0.5)
		case "failed":
			return result, errors.New("cut off")
		}
		return result, nil
	}), "priced")
	step := func(id, model string) Step {
		return Step{ID: id, Name: id, Kind: KindAIText, Inputs: map[string]Value{"text": literal(id), "model": literal(model)}}
	}
	workflow := saveTestWorkflow(t, s, actor, []Step{step("estimated", ""), step("reported", ""), step("unknown", "mystery"), step("failed", "")})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	for range 4 {
		runJob(t, s, run.ID)
	}

	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateFailed, final.State)
	require.Len(t, final.AICalls, 4)
	calls := map[string]WorkflowAICall{}
	for _, call := range final.AICalls {
		calls[call.StepID] = call
	}
	require.InDelta(t, .205, *calls["estimated"].CostUSD, 1e-9)
	require.Equal(t, aiprices.SourceEstimated, calls["estimated"].CostSource)
	require.EqualValues(t, 50_000, calls["estimated"].CachedTokens)
	require.InDelta(t, .5, *calls["reported"].CostUSD, 1e-9)
	require.Equal(t, aiprices.SourceReported, calls["reported"].CostSource)
	require.Nil(t, calls["unknown"].CostUSD)
	require.Empty(t, calls["unknown"].CostSource)
	require.InDelta(t, .205, *calls["failed"].CostUSD, 1e-9, "a failed call still used tokens")
	require.Equal(t, aiprices.SourceEstimated, final.Steps[0].Output["usage"].(map[string]any)["cost_source"])

	want := WorkflowAICost{Calls: 4, Unpriced: 1, Estimated: true, CostUSD: .91}
	summaries, err := s.RunSummaries(t.Context(), actor, "ws", workflow.ID)
	require.NoError(t, err)
	requireCost(t, want, *summaries[0].AICost)
	month, err := s.MonthAICost(t.Context(), actor, "ws", workflow.ID)
	require.NoError(t, err)
	requireCost(t, want, month)

	// A later price never rewrites what a run cost.
	require.NoError(t, prices.SetManual(t.Context(), "priced", aiprices.AIModelRates{AITokenRates: aiprices.AITokenRates{Input: 200, Output: 1000}}))
	again, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, final.AICalls, again.AICalls)

	_, err = s.db.NewUpdate().Model((*usageRecord)(nil)).Set("created_at = ?", time.Now().UTC().AddDate(0, -2, 0)).Where("TRUE").Exec(t.Context())
	require.NoError(t, err)
	month, err = s.MonthAICost(t.Context(), actor, "ws", workflow.ID)
	require.NoError(t, err)
	require.Zero(t, month)
}

func requireCost(t *testing.T, want, got WorkflowAICost) {
	t.Helper()
	require.InDelta(t, want.CostUSD, got.CostUSD, 1e-9)
	got.CostUSD = want.CostUSD
	require.Equal(t, want, got)
}

func TestAICallsKeepTheirRound(t *testing.T) {
	t.Parallel()
	call := usageRecord{StepID: "check#2", Model: "m"}.call()
	require.Equal(t, "check", call.StepID)
	require.Equal(t, 2, call.Round)
	require.Zero(t, usageRecord{StepID: "check"}.call().Round)
}

func TestAMissingPriceTableDoesNotFailAStep(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	_, err := s.db.ExecContext(t.Context(), "DROP TABLE ai_prices")
	require.NoError(t, err)
	s.SetAI(generatorFunc(func(context.Context, ai.GenerateRequest) (ai.GenerateResult, error) {
		return ai.GenerateResult{Text: "ok", Usage: ai.Usage{InputTokens: 10, OutputTokens: -10}}, nil
	}), "model")
	workflow := saveTestWorkflow(t, s, actor, []Step{{ID: "write", Kind: KindAIText, Inputs: map[string]Value{"text": literal("Draft")}}})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	runJob(t, s, run.ID)
	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateSucceeded, final.State)
	require.Nil(t, final.AICalls[0].CostUSD)
	require.Zero(t, final.AICalls[0].OutputTokens)
}
