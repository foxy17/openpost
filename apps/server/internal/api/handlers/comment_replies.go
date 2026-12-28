package handlers

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/openpost/backend/internal/api/middleware"
	"github.com/openpost/backend/internal/services/workflows"
)

type CommentReplyDefaultsInput struct {
	WorkspaceID string `query:"workspace_id" required:"true"`
}
type CommentReplyDefaultsSaveInput struct {
	WorkspaceID string `query:"workspace_id" required:"true"`
	Body        workflows.CommentReplyDefaults
}
type CommentReplyDefaultsOutput struct {
	Body workflows.CommentReplyOverview
}
type CommentReplyModelsOutput struct{ Body workflows.CommentReplyModels }
type CommentReplyPostInput struct {
	WorkspaceID   string `query:"workspace_id" required:"true"`
	PublicationID string `path:"publication_id"`
}
type CommentReplyPostSaveInput struct {
	CommentReplyPostInput
	Body workflows.CommentReplySettings
}
type CommentReplyPostOutput struct{ Body workflows.CommentReplyPost }
type CommentReplyTryInput struct {
	CommentReplyPostInput
	Body workflows.CommentReplyTry
}

func (h *WorkflowHandler) registerCommentReplyRoutes(api huma.API, operation func(id, method, path, summary string) huma.Operation) {
	const defaultsPath, postPath = "/comment-replies/defaults", "/publications/{publication_id}/comment-replies"
	huma.Register(api, operation("get-comment-reply-defaults", http.MethodGet, defaultsPath, "Get how AI comment replies work in this workspace"), func(ctx context.Context, in *CommentReplyDefaultsInput) (*CommentReplyDefaultsOutput, error) {
		item, err := h.service.CommentReplyDefaults(ctx, workspaceActor(ctx, middleware.GetUserID(ctx)), in.WorkspaceID)
		return &CommentReplyDefaultsOutput{Body: item}, workflowHTTPError(err)
	})
	huma.Register(api, operation("save-comment-reply-defaults", http.MethodPut, defaultsPath, "Set how AI comment replies work unless a post chooses otherwise"), func(ctx context.Context, in *CommentReplyDefaultsSaveInput) (*CommentReplyDefaultsOutput, error) {
		item, err := h.service.SaveCommentReplyDefaults(ctx, workspaceActor(ctx, middleware.GetUserID(ctx)), in.WorkspaceID, in.Body)
		return &CommentReplyDefaultsOutput{Body: item}, workflowHTTPError(err)
	})
	huma.Register(api, operation("list-comment-reply-models", http.MethodGet, "/comment-replies/models", "List AI models that can write comment replies"), func(ctx context.Context, in *CommentReplyDefaultsInput) (*CommentReplyModelsOutput, error) {
		item, err := h.service.CommentReplyModels(ctx, workspaceActor(ctx, middleware.GetUserID(ctx)), in.WorkspaceID)
		return &CommentReplyModelsOutput{Body: item}, workflowHTTPError(err)
	})
	huma.Register(api, operation("get-post-comment-replies", http.MethodGet, postPath, "Get a post's AI comment reply settings"), func(ctx context.Context, in *CommentReplyPostInput) (*CommentReplyPostOutput, error) {
		item, err := h.service.CommentReplyPost(ctx, workspaceActor(ctx, middleware.GetUserID(ctx)), in.WorkspaceID, in.PublicationID)
		return &CommentReplyPostOutput{Body: item}, workflowHTTPError(err)
	})
	huma.Register(api, operation("save-post-comment-replies", http.MethodPut, postPath, "Turn a post's AI comment replies on or off and set how they are written"), func(ctx context.Context, in *CommentReplyPostSaveInput) (*CommentReplyPostOutput, error) {
		item, err := h.service.SaveCommentReplyPost(ctx, workspaceActor(ctx, middleware.GetUserID(ctx)), in.WorkspaceID, in.PublicationID, in.Body)
		return &CommentReplyPostOutput{Body: item}, workflowHTTPError(err)
	})
	huma.Register(api, operation("try-comment-reply", http.MethodPost, postPath+"/try", "Write a reply to a sample comment without sending it"), func(ctx context.Context, in *CommentReplyTryInput) (*WorkflowRunOutput, error) {
		item, err := h.service.TryCommentReply(ctx, workspaceActor(ctx, middleware.GetUserID(ctx)), in.WorkspaceID, in.PublicationID, in.Body)
		return &WorkflowRunOutput{Body: item}, workflowHTTPError(err)
	})
}
