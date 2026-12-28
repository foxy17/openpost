package handlers

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/openpost/backend/internal/api/middleware"
	analyticsservice "github.com/openpost/backend/internal/services/analytics"
)

type GetPostGrowthOutput struct {
	Body struct {
		Items []analyticsservice.PostGrowth `json:"items" nullable:"false"`
	}
}

func (h *AnalyticsHandler) registerPostGrowthRoute(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-post-growth",
		Method:      http.MethodGet,
		Path:        "/analytics/posts/{publication_id}/growth",
		Summary:     "Get the reading history of one post",
		Description: "Returns every stored reading of the post's Instagram outputs, oldest first. Never contacts a provider.",
		Tags:        []string{tagAnalytics},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{400, 403, 500},
	}, func(ctx context.Context, input *GetPostResultsInput) (*GetPostGrowthOutput, error) {
		if err := h.requireWorkspaceAccess(ctx, input.WorkspaceID, false); err != nil {
			return nil, err
		}
		items, err := h.service.PostGrowth(ctx, input.WorkspaceID, input.PublicationID)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to load post growth")
		}
		output := &GetPostGrowthOutput{}
		output.Body.Items = items
		return output, nil
	})
}
