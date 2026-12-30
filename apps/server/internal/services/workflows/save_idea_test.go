package workflows

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSaveIdeaStepNeedsTextAndAKnownType(t *testing.T) {
	t.Parallel()
	definition := func(inputs map[string]Value, text string) Definition {
		return Definition{Schema: 1, Source: Source{Kind: "manual"}, Steps: []Step{
			{ID: "idea", Kind: KindSaveIdea, Name: "Save", Inputs: inputs},
			{ID: "note", Kind: KindFields, Name: "Note", Inputs: map[string]Value{"fields": {Literal: map[string]any{"text": text}}}},
		}}
	}
	inputs := func(kind any) map[string]Value {
		return map[string]Value{"text": {Reference: "source.body"}, "type": {Literal: kind}}
	}
	require.NoError(t, Validate(definition(inputs("video"), "{{idea.id}} {{idea.url}} {{idea.text}}"), true))
	require.NoError(t, Validate(definition(inputs("note"), "ok"), true))
	require.ErrorContains(t, Validate(definition(map[string]Value{"type": {Literal: "video"}}, "ok"), true), "configure text")
	require.ErrorContains(t, Validate(definition(inputs("podcast"), "ok"), true), "video or note")
	require.ErrorContains(t, Validate(definition(inputs("video"), "{{idea.revision}}"), true), "does not exist")
	for days, ok := range map[any]bool{float64(4): true, float64(365): true, "": true, nil: true, float64(0): false, float64(366): false, 1.5: false, "soon": false} {
		limited := inputs("video")
		limited["delete_after_days"] = Value{Literal: days}
		if err := Validate(definition(limited, "ok"), true); ok {
			require.NoError(t, err, days)
		} else {
			require.ErrorContains(t, err, "1 to 365 days", days)
		}
	}
}

func TestSaveIdeaPreviewShowsTheTextWithoutAnID(t *testing.T) {
	t.Parallel()
	output := previewOutput(Step{ID: "idea", Kind: KindSaveIdea}, map[string]any{"title": "Lighthouse", "text": "Script", "type": "video"})
	require.Equal(t, "video", previewOutput(Step{Kind: KindSaveIdea}, map[string]any{"text": "Script"})["type"], "a preview must match the run")
	require.Equal(t, map[string]any{"preview": true, "id": "preview-idea", "title": "Lighthouse", "text": "Script", "type": "video", "url": ""}, output)
}
