package handlers

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/openpost/backend/internal/api/middleware"
	analyticsservice "github.com/openpost/backend/internal/services/analytics"
)

type GetPostPollsOutput struct {
	Body struct {
		Items []analyticsservice.PostPoll `json:"items" nullable:"false"`
	}
}

func (h *AnalyticsHandler) registerPostPollsRoute(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-post-polls",
		Method:      http.MethodGet,
		Path:        "/analytics/posts/{publication_id}/polls",
		Summary:     "Get the poll results of one post",
		Description: "Returns the latest stored votes of the post's Instagram polls. Never contacts a provider.",
		Tags:        []string{tagAnalytics},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{400, 403, 500},
	}, func(ctx context.Context, input *GetPostResultsInput) (*GetPostPollsOutput, error) {
		if err := h.requireWorkspaceAccess(ctx, input.WorkspaceID, false); err != nil {
			return nil, err
		}
		items, err := h.service.PostPolls(ctx, input.WorkspaceID, input.PublicationID)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to load poll results")
		}
		output := &GetPostPollsOutput{}
		output.Body.Items = items
		return output, nil
	})
}
