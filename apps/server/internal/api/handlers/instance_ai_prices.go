package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/openpost/backend/internal/services/aiprices"
)

type InstanceAIPricesOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         aiprices.AIPriceStatus
}

type InstanceAIPriceSettingsInput struct {
	Body struct {
		Automatic bool `json:"automatic" doc:"Fetch public list prices every day"`
	}
}

type InstanceAIPriceInput struct {
	Body struct {
		Model string `json:"model" minLength:"1" maxLength:"200"`
		aiprices.AITokenRates
	}
}

type InstanceAIPriceRemoveInput struct {
	Model string `query:"model" required:"true" minLength:"1" maxLength:"200"`
}

func (h *InstanceAdminHandler) registerAIPrices(api huma.API, middlewares huma.Middlewares) {
	operation := func(id, method, path, summary, description string) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: description + " Requires an instance administrator browser session.", Tags: []string{"Admin"}, Middlewares: middlewares, Errors: []int{400, 401, 403}}
	}
	huma.Register(api, operation("get-instance-ai-prices", http.MethodGet, "/admin/ai-prices", "Get AI model prices", "Lists the models workflows used lately and the price their calls are costed at."), h.getAIPrices)
	huma.Register(api, operation("set-instance-ai-price-settings", http.MethodPut, "/admin/ai-prices/settings", "Turn daily AI prices on or off", "Turning it on fetches the public list prices at once. The last good prices stay when it is off or fails."), h.setAIPriceSettings)
	huma.Register(api, operation("set-instance-ai-price", http.MethodPut, "/admin/ai-prices/model", "Set your own price for an AI model", "Your price wins over the public list and applies to later calls."), h.setAIPrice)
	huma.Register(api, operation("remove-instance-ai-price", http.MethodDelete, "/admin/ai-prices/model", "Remove your own price for an AI model", "The model goes back to its public list price, if it has one."), h.removeAIPrice)
	huma.Register(api, operation("fill-instance-ai-costs", http.MethodPost, "/admin/ai-prices/fill", "Estimate this month's calls without a cost", "Uses the current prices. Costs that are already stored never change."), h.fillAICosts)
}

func (h *InstanceAdminHandler) getAIPrices(ctx context.Context, _ *struct{}) (*InstanceAIPricesOutput, error) {
	return h.changeAIPrices(ctx, func(*aiprices.Service) error { return nil })
}

func (h *InstanceAdminHandler) setAIPriceSettings(ctx context.Context, input *InstanceAIPriceSettingsInput) (*InstanceAIPricesOutput, error) {
	return h.changeAIPrices(ctx, func(prices *aiprices.Service) error {
		if err := prices.SetAutomatic(ctx, input.Body.Automatic); err != nil || !input.Body.Automatic {
			return err
		}
		// A failed fetch is part of the status and is tried again later.
		_ = prices.SyncIfDue(ctx)
		return nil
	})
}

func (h *InstanceAdminHandler) setAIPrice(ctx context.Context, input *InstanceAIPriceInput) (*InstanceAIPricesOutput, error) {
	return h.changeAIPrices(ctx, func(prices *aiprices.Service) error {
		return prices.SetManual(ctx, input.Body.Model, aiprices.AIModelRates{AITokenRates: input.Body.AITokenRates})
	})
}

func (h *InstanceAdminHandler) removeAIPrice(ctx context.Context, input *InstanceAIPriceRemoveInput) (*InstanceAIPricesOutput, error) {
	return h.changeAIPrices(ctx, func(prices *aiprices.Service) error { return prices.RemoveManual(ctx, input.Model) })
}

func (h *InstanceAdminHandler) fillAICosts(ctx context.Context, _ *struct{}) (*InstanceAIPricesOutput, error) {
	return h.changeAIPrices(ctx, func(prices *aiprices.Service) error {
		_, err := prices.FillMonth(ctx)
		return err
	})
}

// changeAIPrices answers every request with the prices as they are afterwards.
func (h *InstanceAdminHandler) changeAIPrices(ctx context.Context, change func(*aiprices.Service) error) (*InstanceAIPricesOutput, error) {
	if err := requireBrowserSessionInstanceAdmin(ctx, h.db); err != nil {
		return nil, err
	}
	prices := aiprices.New(h.db)
	if err := change(prices); errors.Is(err, aiprices.ErrInvalid) {
		return nil, huma.Error400BadRequest(err.Error())
	} else if err != nil {
		return nil, huma.Error500InternalServerError("failed to change AI prices")
	}
	status, err := prices.Status(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("failed to load AI prices")
	}
	return &InstanceAIPricesOutput{CacheControl: "no-store", Body: status}, nil
}
