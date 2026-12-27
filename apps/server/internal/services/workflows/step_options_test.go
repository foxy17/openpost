package workflows

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/stretchr/testify/require"
)

func TestAITextStepsUseTheirOwnOptions(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	var requests []ai.GenerateRequest
	var remaining []time.Duration
	var leases []time.Time
	s.SetAI(generatorFunc(func(ctx context.Context, request ai.GenerateRequest) (ai.GenerateResult, error) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		requests, remaining = append(requests, request), append(remaining, time.Until(deadline))
		var record runRecord
		require.NoError(t, s.db.NewSelect().Model(&record).Where("state = ?", StateRunning).Scan(ctx))
		leases = append(leases, *record.LeaseUntil)
		return ai.GenerateResult{Text: "ok"}, nil
	}), "server-model")
	workflow := saveTestWorkflow(t, s, actor, []Step{
		{ID: "plain", Kind: KindAIText, Inputs: map[string]Value{"text": literal("Draft"), "model": literal(""), "timeout": literal("")}},
		{ID: "custom", Kind: KindAIText, Inputs: map[string]Value{"text": literal("Research"), "model": literal("gpt-6.2-sol"), "timeout": literal(300), "reasoning_effort": literal("medium"), "max_output_tokens": literal(8000)}},
	})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	started := time.Now()
	runJob(t, s, run.ID)
	runJob(t, s, run.ID)
	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateSucceeded, final.State)
	require.Len(t, requests, 2)
	require.Equal(t, "server-model", requests[0].Model)
	require.Equal(t, int64(2048), requests[0].MaxOutputTokens)
	require.Empty(t, requests[0].ReasoningEffort)
	require.InDelta(t, 90, remaining[0].Seconds(), 10)
	require.InDelta(t, 180, leases[0].Sub(started).Seconds(), 15)
	require.Equal(t, "gpt-6.2-sol", requests[1].Model)
	require.Equal(t, int64(8000), requests[1].MaxOutputTokens)
	require.Equal(t, ai.ReasoningEffortMedium, requests[1].ReasoningEffort)
	require.Equal(t, 5*time.Minute, requests[1].Timeout)
	require.InDelta(t, 300, remaining[1].Seconds(), 10)
	require.InDelta(t, 360, leases[1].Sub(started).Seconds(), 15, "the lease must outlast the step")
	var usage []usageRecord
	require.NoError(t, s.db.NewSelect().Model(&usage).Where("step_id = ?", "custom").Scan(t.Context()))
	require.Equal(t, "gpt-6.2-sol", usage[0].Model)
}

func TestAIStepTimeoutIsNamedInTheRun(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	s.SetAI(generatorFunc(func(ctx context.Context, _ ai.GenerateRequest) (ai.GenerateResult, error) {
		<-ctx.Done()
		return ai.GenerateResult{}, ctx.Err()
	}), "server-model")
	workflow := saveTestWorkflow(t, s, actor, []Step{{ID: "slow", Kind: KindAIText, Inputs: map[string]Value{"text": literal("Draft"), "timeout": literal(1)}}})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	runJob(t, s, run.ID)
	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateFailed, final.State)
	require.Contains(t, final.Error, "timed out after 1 seconds")
}

func TestAIStepOptionsRejectUnsafeValues(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		kind, input string
		value       Value
	}{
		"model from run data":        {KindAIText, "model", reference("source.body")},
		"model token":                {KindAIText, "model", literal("{{source.body}}")},
		"model with spaces":          {KindAIText, "model", literal("two models")},
		"unknown effort":             {KindAIText, "reasoning_effort", literal("extreme")},
		"fractional output":          {KindAIText, "max_output_tokens", literal(10.5)},
		"too much output":            {KindAIText, "max_output_tokens", literal(32769)},
		"text timeout too long":      {KindAIText, "timeout", literal(301)},
		"decision timeout too long":  {KindAIDecision, "timeout", literal(151)},
		"timeout below the minimum":  {KindAIText, "timeout", literal(0)},
		"decision timeout reference": {KindAIDecision, "timeout", reference("source.body")},
	} {
		t.Run(name, func(t *testing.T) {
			err := validateAIStepOptions(Step{ID: "ai", Name: "AI", Kind: test.kind, Inputs: map[string]Value{test.input: test.value}})
			require.ErrorIs(t, err, ErrInvalid)
		})
	}
}

func TestHTTPStepTimeoutReplacesTheSharedClientLimit(t *testing.T) {
	t.Parallel()
	timeout, err := requestTimeout(map[string]any{"timeout": 300.0})
	require.NoError(t, err)
	require.Equal(t, 5*time.Minute, timeout)
	_, err = requestTimeout(map[string]any{"timeout": 301.0})
	require.Error(t, err)

	s := NewService(nil, nil, nil)
	s.client = &http.Client{Timeout: 20 * time.Millisecond, Transport: responseTransport(func(request *http.Request) (*http.Response, error) {
		select {
		case <-request.Context().Done():
			return nil, errors.New("stopped by the shared client")
		case <-time.After(200 * time.Millisecond):
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		}
	})}
	output, err := s.request(t.Context(), "ws", "key", map[string]any{"url": "https://8.8.8.8/slow", "method": "GET", "timeout": 5.0})
	require.NoError(t, err)
	require.Equal(t, "ok", output["body"])
}
