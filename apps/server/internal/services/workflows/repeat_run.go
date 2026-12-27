package workflows

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/openpost/backend/internal/services/workspaceaccess"
)

// maxRepeatResultBytes bounds the saved results of a run before another round.
const maxRepeatResultBytes = 8 << 20

const (
	repeatStoppedByRounds = "rounds"
	repeatStoppedByCalls  = "calls"
	repeatStoppedBySize   = "size"
)

// activeRepeat finds the block the run is inside. Its result stays running from
// the first round to the last, so a restart resumes in the same round.
func activeRepeat(results []StepResult) *StepResult {
	for i := range results {
		if results[i].Kind == KindRepeat && results[i].State == StateRunning {
			return &results[i]
		}
	}
	return nil
}

// currentRound is zero outside a Repeat block.
func currentRound(results []StepResult) int {
	active := activeRepeat(results)
	if active == nil {
		return 0
	}
	round, _ := number(active.Output["round"])
	return int(round)
}

// forRound gives a paid call its own identity in each round. Step IDs cannot
// contain "#", so the key never matches another step.
func forRound(step Step, round int) Step {
	if round > 0 {
		step.ID += "#" + strconv.Itoa(round)
	}
	return step
}

// stepValues are the results a step may reference, latest round last.
func stepValues(run *Run) map[string]any {
	values := map[string]any{"source": run.Source}
	for _, result := range run.Steps {
		if result.State == StateSucceeded {
			values[result.StepID] = result.Output
		}
	}
	if active := activeRepeat(run.Steps); active != nil {
		scope := maps.Clone(active.Output)
		scope["previous"] = previousResults(run, active.StepID, currentRound(run.Steps), values)
		values[active.StepID] = scope
	}
	return values
}

func previousResults(run *Run, repeatID string, round int, values map[string]any) map[string]any {
	previous := map[string]any{}
	if round == 1 {
		block := findStep(run.Definition.Steps, func(step Step) bool { return step.ID == repeatID })
		if block != nil && block.Repeat != nil {
			for id, start := range block.Repeat.Start {
				previous[id] = values[start]
			}
		}
		return previous
	}
	for _, result := range run.Steps {
		if result.Round == round-1 && result.State == StateSucceeded {
			previous[result.StepID] = result.Output
		}
	}
	return previous
}

// advanceRepeat opens the block on its first visit. Every later visit follows
// the last repeated step, and decides whether to go round again.
func (s *Service) advanceRepeat(ctx context.Context, record runRecord, run *Run, remaining []Step) error {
	step := remaining[0]
	active := activeRepeat(run.Steps)
	if active == nil {
		run.Steps = append(run.Steps, StepResult{
			StepID: step.ID, Kind: step.Kind, Name: step.Name, State: StateRunning, StartedAt: time.Now().UTC(),
			Inputs: map[string]any{}, Output: map[string]any{"round": 1, "feedback": "", "history": []any{}},
		})
		return s.finishRunStep(ctx, record, run.Steps, slices.Concat(step.Then, remaining), StateQueued, "", nil)
	}
	round := currentRound(run.Steps)
	passed, err := s.checkRound(ctx, record, run, step, active)
	if err != nil {
		return s.closeRepeat(ctx, record, run, active, remaining, err)
	}
	history, _ := active.Output["history"].([]any)
	active.Output["history"] = append(history, map[string]any{"round": round, "passed": passed, "feedback": active.Output["feedback"]})
	stoppedBy := ""
	if !passed {
		if stoppedBy, err = s.repeatStop(ctx, record, run, remaining, round); err != nil {
			return err
		}
		if stoppedBy == "" {
			active.Output["round"] = round + 1
			return s.finishRunStep(ctx, record, run.Steps, slices.Concat(step.Then, remaining), StateQueued, "", nil)
		}
	}
	maps.Copy(active.Output, map[string]any{"rounds": round, "passed": passed, "stopped_by": stoppedBy})
	next := remaining[1:]
	if !passed {
		switch step.Repeat.OnExhausted {
		case RepeatStop:
			return s.closeRepeat(ctx, record, run, active, remaining, fmt.Errorf("%s did not pass in %d rounds", step.Name, round))
		case RepeatRunSteps:
			next = slices.Concat(step.Else, next)
		}
	}
	return s.closeRepeat(ctx, record, run, active, next, nil)
}

func (s *Service) closeRepeat(ctx context.Context, record runRecord, run *Run, active *StepResult, remaining []Step, failure error) error {
	now := time.Now().UTC()
	active.CompletedAt = &now
	active.State = StateSucceeded
	state := StateQueued
	if len(remaining) == 0 {
		state = StateSucceeded
	}
	if failure != nil {
		active.State, state = StateFailed, StateFailed
		active.Error = failure.Error()
	}
	return s.finishRunStep(ctx, record, run.Steps, remaining, state, active.Error, nil)
}

func (s *Service) checkRound(ctx context.Context, record runRecord, run *Run, step Step, active *StepResult) (bool, error) {
	if record.Mode == ModePreview {
		return true, nil
	}
	inputs, err := resolveInputs(step, stepValues(run))
	if err != nil {
		return false, err
	}
	active.Inputs = inputs
	var passed bool
	if step.Repeat.Check == RepeatCheckComparison {
		passed, err = compare(inputs)
	} else {
		decision := forRound(Step{ID: step.ID, Kind: KindAIDecision, Name: step.Name}, currentRound(run.Steps))
		var output map[string]any
		output, err = s.externalEffect(ctx, record, decision, inputs)
		passed = output["matched"] == true
	}
	if err != nil {
		return false, err
	}
	// Only a finished check moves the feedback on, so a retry asks the same thing.
	active.Output["feedback"] = textInput(inputs, "feedback")
	return passed, nil
}

// repeatStop explains why another round may not start, or returns nothing.
func (s *Service) repeatStop(ctx context.Context, record runRecord, run *Run, remaining []Step, round int) (string, error) {
	step := remaining[0]
	if round >= step.Repeat.MaxRounds {
		return repeatStoppedByRounds, nil
	}
	if stop := sizeStop(run.Steps); stop != "" {
		return stop, nil
	}
	if s.aiMonthlyCalls == 0 {
		return "", nil
	}
	used, err := monthlyAICalls(ctx, s.db, record.WorkspaceID, time.Now().UTC())
	if err != nil {
		return "", err
	}
	if used+roundAICalls(step)+aiCalls(step.Else)+aiCalls(remaining[1:]) > s.aiMonthlyCalls {
		return repeatStoppedByCalls, nil
	}
	return "", nil
}

func sizeStop(results []StepResult) string {
	if encoded, err := marshalStepResults(results); err != nil || len(encoded) > maxRepeatResultBytes {
		return repeatStoppedBySize
	}
	return ""
}

func roundAICalls(step Step) int64 {
	calls := aiCalls(step.Then)
	if step.Repeat.Check == RepeatCheckAIDecision {
		calls++
	}
	return calls
}

// aiCalls is the most calls a list of steps can make, following the costliest
// branch of each decision.
func aiCalls(steps []Step) int64 {
	var total int64
	for _, step := range steps {
		if step.Kind == KindRepeat {
			total += int64(step.Repeat.MaxRounds)*roundAICalls(step) + aiCalls(step.Else)
			continue
		}
		if isAIStep(step.Kind) {
			total++
		}
		var branch int64
		for _, steps := range step.Branches() {
			branch = max(branch, aiCalls(steps))
		}
		total += branch
	}
	return total
}

// reuseStep keeps the last round's result when the step's redo rule does not
// ask for a new one.
func reuseStep(run *Run, step Step) (*StepResult, error) {
	round := currentRound(run.Steps)
	if round < 2 || step.RedoWhen == nil {
		return nil, nil
	}
	index := slices.IndexFunc(run.Steps, func(result StepResult) bool {
		return result.StepID == step.ID && result.Round == round-1 && result.State == StateSucceeded
	})
	if index < 0 {
		return nil, errors.New("the last round has no result to keep")
	}
	rule, err := resolveInputs(Step{Kind: KindCondition, Inputs: step.RedoWhen}, stepValues(run))
	if err != nil {
		return nil, err
	}
	redo, err := compare(rule)
	if err != nil || redo {
		return nil, err
	}
	now := time.Now().UTC()
	kept := run.Steps[index]
	kept.Round, kept.Reused, kept.StartedAt, kept.CompletedAt = round, true, now, &now
	return &kept, nil
}

// ranOutOfRounds reports a block whose last check finished without passing.
func ranOutOfRounds(results []StepResult, step Step) bool {
	return step.Kind == KindRepeat && slices.ContainsFunc(results, func(result StepResult) bool {
		return result.StepID == step.ID && result.State == StateFailed && result.Output["stopped_by"] != nil
	})
}

// resumableResults are the finished results a retry carries over. A block that
// failed inside a round reopens in that round.
func resumableResults(results []StepResult, head Step) []StepResult {
	kept := slices.Clone(results)
	for i := range kept {
		if kept[i].Kind == KindRepeat && kept[i].State == StateFailed {
			kept[i].State, kept[i].Error, kept[i].CompletedAt = StateRunning, "", nil
		}
	}
	round := currentRound(kept)
	return slices.DeleteFunc(kept, func(result StepResult) bool {
		if result.Kind == KindRepeat && result.State == StateRunning {
			return false
		}
		return result.State != StateSucceeded || result.StepID == head.ID && result.Round == round
	})
}

// advanceStep runs one ordinary step, or keeps its last result in a new round.
func (s *Service) advanceStep(ctx context.Context, record runRecord, run *Run, remaining []Step, authority workspaceaccess.StoredAuthority) error {
	kept, err := reuseStep(run, remaining[0])
	if err != nil {
		return s.finishRunStep(ctx, record, run.Steps, remaining, StateFailed, remaining[0].Name+": redo rule: "+err.Error(), nil)
	}
	if kept == nil {
		return s.advanceRun(ctx, record, run, remaining, authority)
	}
	run.Steps = append(run.Steps, *kept)
	return s.finishRunStep(ctx, record, run.Steps, remaining[1:], StateQueued, "", nil)
}
