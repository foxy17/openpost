package workflows

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func codeStep(id, code string, data map[string]any) Step {
	return Step{ID: id, Kind: KindCode, Name: id, Inputs: map[string]Value{"code": literal(code), "data": literal(data)}}
}

// repeatBlock fixes a draft, then checks it, until the check reports ok.
func repeatBlock(edit func(*Step)) []Step {
	fix := Step{ID: "fix", Kind: KindAIText, Name: "Fix", Inputs: map[string]Value{"text": literal("Round {{loop.round}}. Last: {{loop.previous.fix.text}}. Notes: {{loop.feedback}}")}}
	verify := Step{ID: "verify", Kind: KindAIText, Name: "Verify", Inputs: map[string]Value{"text": literal("Check {{fix.text}}")}}
	loop := Step{
		ID: "loop", Kind: KindRepeat, Name: "Fix, then verify",
		Repeat: &WorkflowRepeat{MaxRounds: 3, Check: RepeatCheckComparison, OnExhausted: RepeatContinue, Start: map[string]string{"fix": "write"}},
		Inputs: map[string]Value{"left": reference("verify.text"), "operator": literal("equals"), "right": literal("ok"), "feedback": reference("verify.text")},
		Then:   []Step{fix, verify},
	}
	if edit != nil {
		edit(&loop)
	}
	return []Step{
		{ID: "write", Kind: KindAIText, Name: "Write", Inputs: map[string]Value{"text": literal("Write it")}},
		loop,
		{ID: "save", Kind: KindDraft, Name: "Save", Inputs: map[string]Value{"text": literal("{{fix.text}} after {{loop.rounds}} rounds, passed {{loop.passed}}")}},
	}
}

func validateSteps(steps []Step, complete bool) error {
	return Validate(Definition{Schema: 1, Source: Source{Kind: "manual"}, Steps: steps}, complete)
}

func TestRepeatAcceptsItsOwnScope(t *testing.T) {
	t.Parallel()
	require.NoError(t, validateSteps(repeatBlock(nil), true))
	require.NoError(t, validateSteps(repeatBlock(func(loop *Step) {
		loop.Then[0].RedoWhen = map[string]Value{"left": reference("loop.previous.verify.text"), "operator": literal("contains"), "right": literal("fix")}
	}), true), "a redo rule may read any step of the last round")
	require.NoError(t, validateSteps(repeatBlock(func(loop *Step) {
		loop.Repeat.Check = RepeatCheckAIDecision
		loop.Inputs = map[string]Value{"text": reference("verify.text"), "instructions": literal("Is it ready?")}
	}), true))
	require.NoError(t, validateSteps(repeatBlock(func(loop *Step) {
		loop.Repeat.OnExhausted = RepeatRunSteps
		loop.Else = []Step{{ID: "warn", Kind: KindDraft, Name: "Warn", Inputs: map[string]Value{"text": reference("loop.feedback")}}}
	}), true))
}

func TestRepeatRejectsUnsafeOrIncompleteBlocks(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		edit    func(*Step)
		message string
	}{
		"no settings":     {func(l *Step) { l.Repeat = nil }, "set how this block repeats"},
		"no steps":        {func(l *Step) { l.Then = nil }, "add at least one step to repeat"},
		"too few rounds":  {func(l *Step) { l.Repeat.MaxRounds = 0 }, "between 1 and 5 rounds"},
		"too many rounds": {func(l *Step) { l.Repeat.MaxRounds = 6 }, "between 1 and 5 rounds"},
		"no check":        {func(l *Step) { delete(l.Inputs, "left") }, "configure left"},
		"unknown check":   {func(l *Step) { l.Repeat.Check = "sometimes" }, "choose how to check each round"},
		"unknown ending":  {func(l *Step) { l.Repeat.OnExhausted = "again" }, "choose what happens when rounds run out"},
		"missing ending":  {func(l *Step) { l.Repeat.OnExhausted = RepeatRunSteps }, "add a step to run when rounds run out"},
		"unused ending":   {func(l *Step) { l.Else = []Step{codeStep("late", "return {}", nil)} }, "choose to run the steps for when rounds run out"},
		"nested block":    {func(l *Step) { l.Then = append(l.Then, Step{ID: "inner", Kind: KindRepeat, Name: "Inner"}) }, "cannot be used inside a Repeat block"},
		"draft inside": {func(l *Step) {
			l.Then = append(l.Then, Step{ID: "post", Kind: KindDraft, Name: "Post", Inputs: map[string]Value{"text": literal("hi")}})
		}, "cannot be used inside a Repeat block"},
		"draft in a branch": {func(l *Step) {
			l.Then = append(l.Then, Step{ID: "if", Kind: KindCondition, Name: "If", Inputs: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}, Then: []Step{{ID: "post", Kind: KindDraft, Name: "Post", Inputs: map[string]Value{"text": literal("hi")}}}})
		}, "cannot be used inside a Repeat block"},
		"router inside": {func(l *Step) {
			l.Then = append(l.Then, Step{ID: "route", Kind: KindAIRouter, Name: "Route"})
		}, "cannot be used inside a Repeat block"},
		"redo inside a branch": {func(l *Step) {
			kept := codeStep("kept", "return {}", nil)
			kept.RedoWhen = map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}
			l.Then = append(l.Then, Step{ID: "if", Kind: KindCondition, Name: "If", Inputs: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}, Then: []Step{kept}})
		}, "only steps directly inside a Repeat block"},
		"no first value":    {func(l *Step) { l.Repeat.Start = nil }, "does not exist on that step"},
		"deleted start":     {func(l *Step) { l.Repeat.Start = map[string]string{"fix": "gone"} }, "choose an earlier step for the first round"},
		"start of stranger": {func(l *Step) { l.Repeat.Start["gone"] = "write" }, "choose an earlier step for the first round"},
		"later step":        {func(l *Step) { l.Then[0].Inputs["text"] = reference("verify.text") }, "preceding step"},
		"unfinished redo":   {func(l *Step) { l.Then[0].RedoWhen = map[string]Value{"left": literal("a")} }, "finish the redo rule"},
		"redo on a branch": {func(l *Step) {
			l.Then = append(l.Then, Step{ID: "if", Kind: KindCondition, Name: "If", RedoWhen: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}, Inputs: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}})
		}, "redo rule"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := validateSteps(repeatBlock(test.edit), true)
			require.ErrorIs(t, err, ErrInvalid)
			require.ErrorContains(t, err, test.message)
		})
	}
	outside := repeatBlock(nil)
	outside[0].RedoWhen = map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}
	require.ErrorContains(t, validateSteps(outside, true), "redo rule")
	leaked := repeatBlock(nil)
	leaked[2].Inputs["text"] = reference("loop.round")
	require.ErrorIs(t, validateSteps(leaked, true), ErrInvalid, "the round number belongs to the block")
}

func TestUnfinishedRepeatSavesAsADraft(t *testing.T) {
	t.Parallel()
	empty := []Step{{ID: "loop", Kind: KindRepeat, Name: "Repeat", Inputs: map[string]Value{}}}
	require.NoError(t, validateSteps(empty, false))
	require.ErrorIs(t, validateSteps(empty, true), ErrInvalid)
}
