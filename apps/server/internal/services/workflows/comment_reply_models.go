package workflows

import (
	"context"
	"slices"
	"time"

	"github.com/openpost/backend/internal/services/workspaceaccess"
)

const (
	maxReplyRecentModels    = 10
	recentReplyModelsWindow = 90 * 24 * time.Hour
	modelListTimeout        = 5 * time.Second
)

// ModelLister is an AI provider that can name the models it offers.
type ModelLister interface {
	ListModels(context.Context) ([]string, error)
}

type CommentReplyModels struct {
	Models []string `json:"models" nullable:"false" doc:"Models used lately, then every other model the AI provider offers"`
}

// CommentReplyModels lists models to choose from. A provider that cannot list
// its models still leaves the ones this workspace used.
func (s *Service) CommentReplyModels(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID string) (CommentReplyModels, error) {
	if _, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelAdminister); err != nil {
		return CommentReplyModels{}, err
	}
	result := CommentReplyModels{Models: []string{}}
	if err := s.db.NewSelect().Model((*usageRecord)(nil)).Column("model").
		Where("workspace_id = ? AND kind = ? AND state = ? AND model <> '' AND created_at >= ?", workspaceID, KindAIText, StateSucceeded, time.Now().UTC().Add(-recentReplyModelsWindow)).
		Group("model").OrderExpr("MAX(created_at) DESC").Limit(maxReplyRecentModels).Scan(ctx, &result.Models); err != nil {
		return CommentReplyModels{}, err
	}
	lister, ok := s.generator.(ModelLister)
	if !ok {
		return result, nil
	}
	listCtx, cancel := context.WithTimeout(ctx, modelListTimeout)
	defer cancel()
	offered, err := lister.ListModels(listCtx)
	if err != nil {
		return result, nil //nolint:nilerr // The list is a convenience. Any model name can be typed.
	}
	slices.Sort(offered)
	for _, model := range offered {
		if !slices.Contains(result.Models, model) {
			result.Models = append(result.Models, model)
		}
	}
	return result, nil
}
