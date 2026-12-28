package workflows

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/pythonrunner"
)

const (
	defaultAITimeout       = 90 * time.Second
	maxAITextTimeout       = 5 * time.Minute
	maxAIDecisionTimeout   = 150 * time.Second // the decision client's own request limit
	defaultHTTPTimeout     = 20 * time.Second
	maxHTTPTimeout         = 5 * time.Minute
	defaultAIOutputTokens  = 2048
	maxAIOutputTokens      = 32768
	maxAIModelNameBytes    = 200
	stepLeaseSafetyMargin  = time.Minute
	minStepTimeoutSeconds  = 1
	stepOptionModel        = "model"
	stepOptionTimeout      = "timeout"
	stepOptionEffort       = "reasoning_effort"
	stepOptionOutputTokens = "max_output_tokens"
)

var reasoningEfforts = []ai.ReasoningEffort{
	ai.ReasoningEffortNone, ai.ReasoningEffortMinimal, ai.ReasoningEffortLow,
	ai.ReasoningEffortMedium, ai.ReasoningEffortHigh,
}

// aiStepOptions are the author's overrides for one AI step. An empty model
// keeps the server's configured model.
type aiStepOptions struct {
	Model           string
	Timeout         time.Duration
	ReasoningEffort ai.ReasoningEffort
	MaxOutputTokens int64
}

func isAIStep(kind string) bool {
	return kind == KindAIText || kind == KindAIDecision || kind == KindAIRouter
}

// emptyOption treats a cleared editor field like an absent one.
func emptyOption(value any) bool {
	text, ok := value.(string)
	return value == nil || (ok && strings.TrimSpace(text) == "")
}

func secondsOption(value any, fallback, limit time.Duration) (time.Duration, error) {
	if emptyOption(value) {
		return fallback, nil
	}
	seconds, err := number(value)
	if err != nil || seconds < minStepTimeoutSeconds || seconds > limit.Seconds() {
		return 0, fmt.Errorf("timeout must be between %d and %d seconds", minStepTimeoutSeconds, int(limit.Seconds()))
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

func parseAIStepOptions(kind string, inputs map[string]any) (aiStepOptions, error) {
	options := aiStepOptions{MaxOutputTokens: defaultAIOutputTokens}
	limit := maxAIDecisionTimeout
	if kind == KindAIText {
		limit = maxAITextTimeout
	}
	var err error
	if options.Timeout, err = secondsOption(inputs[stepOptionTimeout], defaultAITimeout, limit); err != nil {
		return aiStepOptions{}, err
	}
	if kind != KindAIText {
		return options, nil
	}
	if value := inputs[stepOptionModel]; !emptyOption(value) {
		model, ok := value.(string)
		model = strings.TrimSpace(model)
		if !ok || len(model) > maxAIModelNameBytes || strings.ContainsAny(model, " \t\r\n") {
			return aiStepOptions{}, errors.New("enter one model name without spaces")
		}
		options.Model = model
	}
	if value := inputs[stepOptionEffort]; !emptyOption(value) {
		effort, ok := value.(string)
		options.ReasoningEffort = ai.ReasoningEffort(effort)
		if !ok || !slices.Contains(reasoningEfforts, options.ReasoningEffort) {
			return aiStepOptions{}, errors.New("choose a supported reasoning effort")
		}
	}
	if value := inputs[stepOptionOutputTokens]; !emptyOption(value) {
		tokens, err := number(value)
		if err != nil || tokens < 1 || tokens > maxAIOutputTokens || tokens != float64(int64(tokens)) {
			return aiStepOptions{}, fmt.Errorf("output limit must be a whole number between 1 and %d tokens", maxAIOutputTokens)
		}
		options.MaxOutputTokens = int64(tokens)
	}
	return options, nil
}

// validateAIStepOptions requires authored values. Data from a feed or comment
// must never choose which model runs or how much it may cost.
func validateAIStepOptions(step Step) error {
	if !isAIStep(step.Kind) {
		return nil
	}
	inputs := map[string]any{}
	for _, name := range []string{stepOptionModel, stepOptionTimeout, stepOptionEffort, stepOptionOutputTokens} {
		binding, exists := step.Inputs[name]
		if !exists {
			continue
		}
		text, _ := binding.Literal.(string)
		if binding.Reference != "" || strings.Contains(text, "{{") {
			return invalid(step.Name + ": " + name + " must be entered directly")
		}
		inputs[name] = binding.Literal
	}
	if _, err := parseAIStepOptions(step.Kind, inputs); err != nil {
		return invalid(step.Name + ": " + err.Error())
	}
	return nil
}

// extendStepLease keeps the run claimed for as long as its slow step may take,
// so a sweep cannot hand an active step to another worker. Short steps keep the
// lease that executeRun already set.
func (s *Service) extendStepLease(ctx context.Context, record runRecord, step Step, inputs map[string]any) error {
	var timeout time.Duration
	var err error
	switch step.Kind {
	case KindHTTP:
		timeout, err = requestTimeout(inputs)
	case KindPython:
		var options pythonOptions
		options, err = parsePythonOptions(inputs)
		timeout = options.Timeout + pythonrunner.StartAllowance
	default:
		var options aiStepOptions
		options, err = parseAIStepOptions(step.Kind, inputs)
		timeout = options.Timeout
	}
	if err != nil {
		return err
	}
	if timeout+stepLeaseSafetyMargin <= runLeaseDuration {
		return nil
	}
	result, err := s.db.NewUpdate().Model((*runRecord)(nil)).
		Set("lease_until = ?", time.Now().UTC().Add(timeout+stepLeaseSafetyMargin)).
		Where("id = ? AND state = ? AND lease_token = ?", record.ID, StateRunning, record.LeaseToken).Exec(ctx)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrState, err)
	}
	return nil
}
