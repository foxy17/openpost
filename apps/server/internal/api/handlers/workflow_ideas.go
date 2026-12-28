package handlers

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/openpost/backend/internal/services/scratchpad"
	"github.com/openpost/backend/internal/services/workflows"
)

// saveIdea keeps a result on the Ideas page. The text is only ever a note, so
// nothing here is ready to post.
func (a workflowActions) saveIdea(ctx context.Context, input workflows.EffectRequest) (map[string]any, error) {
	title, text := strings.TrimSpace(workflowText(input.Inputs, "title")), workflowText(input.Inputs, "text")
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("enter the idea text")
	}
	// Ideas have no title field. The first line names the card.
	note := text
	if title != "" {
		note = title + "\n\n" + text
	}
	if utf8.RuneCountInString(note) > scratchpad.MaxText {
		return nil, errors.New("one idea holds up to 50,000 characters; shorten the text or save it in two steps")
	}
	idea := scratchpad.ScratchpadInput{
		WorkspaceID: input.Authority.WorkspaceID,
		Kind:        cmp.Or(workflowText(input.Inputs, "type"), scratchpad.KindVideo),
		Text:        note,
		PlannedDate: strings.TrimSpace(workflowText(input.Inputs, "planned_date")),
		SourceURL:   strings.TrimSpace(workflowText(input.Inputs, "source_url")),
	}
	id, err := scratchpad.New(a.publications.db).CreateOnce(ctx, workspaceActor(ctx, input.Authority.UserID), workflowReceipt(input, "save-idea"), idea)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "type": idea.Kind, "title": title, "text": text, "url": "/ideas#scratch-" + id}, nil
}
