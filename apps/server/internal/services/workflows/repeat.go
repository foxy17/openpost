package workflows

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	RepeatCheckComparison = "comparison"
	RepeatCheckAIDecision = "ai_decision"

	RepeatContinue = "continue"
	RepeatStop     = "stop"
	RepeatRunSteps = "steps"

	maxRepeatRounds = 5
)

// WorkflowRepeat runs a step's Then list again until its check passes. Else
// holds the steps to run when rounds run out.
type WorkflowRepeat struct {
	MaxRounds   int               `json:"max_rounds" minimum:"0" maximum:"5"`
	Check       string            `json:"check" enum:"comparison,ai_decision"`
	OnExhausted string            `json:"on_exhausted" enum:"continue,stop,steps" doc:"What happens when no round passes: continue with passed set to false, stop the run, or run the else steps"`
	Start       map[string]string `json:"start,omitempty" doc:"For the first round, the earlier step that stands in for each repeated step's previous result"`
}

// repeatableKinds can run many times without publishing or saving anything. An
// AI router is left out because an uncertain choice drops all later steps.
var repeatableKinds = []string{
	KindAIText, KindAIDecision, KindCondition, KindCode, KindHTTP, KindFeed,
	KindFields, KindText, KindJSON, KindFilter, KindSort, KindLimit, KindMerge, KindDate, KindURL,
}

var comparisonInputs = []string{"left", "operator", "right"}

func (repeat WorkflowRepeat) checkInputs() []string {
	if repeat.Check == RepeatCheckAIDecision {
		return requiredInputs[KindAIDecision]
	}
	return comparisonInputs
}

// validateBody checks the repeated steps and returns the scope their check may
// use: everything before the block, this round's results and the round itself.
func (v *definitionValidator) validateBody(step Step, available map[string]bool, depth int) (map[string]bool, error) {
	if v.complete {
		if err := validateRepeat(step); err != nil {
			return nil, err
		}
	}
	scope := maps.Clone(available)
	for _, field := range []string{"", ".round", ".feedback"} {
		scope[step.ID+field] = true
	}
	redoScope := maps.Clone(scope)
	for _, child := range step.Then {
		for _, field := range outputFields(child) {
			redoScope[previousField(step.ID, child.ID, field)] = true
		}
	}
	for _, child := range step.Then {
		if err := v.validateRedo(child, redoScope); err != nil {
			return nil, err
		}
	}
	if err := v.addFirstRound(step, available, scope); err != nil {
		return nil, err
	}
	v.bodyDepth = depth + 1
	err := v.walk(step.Then, scope, v.bodyDepth)
	v.bodyDepth = 0
	return scope, err
}

// addFirstRound offers a previous result to prompts only where the first round
// has another step's result to use in its place.
func (v *definitionValidator) addFirstRound(step Step, available, scope map[string]bool) error {
	if step.Repeat == nil {
		return nil
	}
	for id, start := range step.Repeat.Start {
		index := slices.IndexFunc(step.Then, func(child Step) bool { return child.ID == id })
		if index < 0 || !available[start] || start == "source" {
			if v.complete {
				return invalid(step.Name + ": choose an earlier step for the first round")
			}
			continue
		}
		for _, field := range outputFields(step.Then[index]) {
			if available[joinField(start, field)] {
				scope[previousField(step.ID, id, field)] = true
			}
		}
	}
	return nil
}

func validateRepeat(step Step) error {
	repeat := step.Repeat
	switch {
	case repeat == nil:
		return invalid(step.Name + ": set how this block repeats")
	case repeat.MaxRounds < 1 || repeat.MaxRounds > maxRepeatRounds:
		return invalid(fmt.Sprintf("%s: choose between 1 and %d rounds", step.Name, maxRepeatRounds))
	case !slices.Contains([]string{RepeatCheckComparison, RepeatCheckAIDecision}, repeat.Check):
		return invalid(step.Name + ": choose how to check each round")
	case !slices.Contains([]string{RepeatContinue, RepeatStop, RepeatRunSteps}, repeat.OnExhausted):
		return invalid(step.Name + ": choose what happens when rounds run out")
	case len(step.Then) == 0:
		return invalid(step.Name + ": add at least one step to repeat")
	case repeat.OnExhausted == RepeatRunSteps && len(step.Else) == 0:
		return invalid(step.Name + ": add a step to run when rounds run out")
	case repeat.OnExhausted != RepeatRunSteps && len(step.Else) > 0:
		return invalid(step.Name + ": choose to run the steps for when rounds run out, or remove them")
	}
	return requireInputs(step.Name, step.Inputs, repeat.checkInputs())
}

// validateRedo allows a rule only on steps that own no branches, because a kept
// step must be able to stand in for the whole step.
func (v *definitionValidator) validateRedo(step Step, scope map[string]bool) error {
	if step.RedoWhen == nil {
		return nil
	}
	if slices.Contains([]string{KindCondition, KindAIDecision}, step.Kind) {
		return invalid(step.Name + ": a step with branches cannot have a redo rule")
	}
	if v.complete && requireInputs(step.Name, step.RedoWhen, comparisonInputs) != nil {
		return invalid(step.Name + ": finish the redo rule")
	}
	for name, binding := range step.RedoWhen {
		if err := validateBinding(binding, scope, v.complete); err != nil {
			return fmt.Errorf("%s: redo rule: %s: %w", step.Name, name, err)
		}
	}
	return nil
}

func (v *definitionValidator) validatePlacement(step Step, depth int) error {
	if v.bodyDepth > 0 && !slices.Contains(repeatableKinds, step.Kind) {
		return invalid(step.Name + " cannot be used inside a Repeat block")
	}
	if step.RedoWhen != nil && (v.bodyDepth == 0 || depth != v.bodyDepth) {
		return invalid(step.Name + ": only steps directly inside a Repeat block can have a redo rule")
	}
	return nil
}

func joinField(path, field string) string {
	if strings.HasPrefix(field, "[") {
		return path + field
	}
	return path + "." + field
}

func previousField(repeatID, stepID, field string) string {
	return joinField(repeatID+".previous."+stepID, field)
}
