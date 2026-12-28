package ai

import (
	"context"

	"github.com/openai/openai-go/v3/option"
)

// ListModels names the models that this key can use.
func (o *OpenRouter) ListModels(ctx context.Context) ([]string, error) {
	page, err := o.client.Models.List(ctx, option.WithMaxRetries(0))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(page.Data))
	for _, model := range page.Data {
		if model.ID != "" {
			names = append(names, model.ID)
		}
	}
	return names, nil
}
