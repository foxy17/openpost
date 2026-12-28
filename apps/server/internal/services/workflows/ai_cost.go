package workflows

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/uptrace/bun"
)

// WorkflowAICall is one paid call of a run. A cost is unknown, never zero, when
// neither the provider nor a price gives one.
type WorkflowAICall struct {
	StepID       string   `json:"step_id"`
	Round        int      `json:"round,omitempty"`
	Model        string   `json:"model"`
	State        string   `json:"state"`
	InputTokens  int64    `json:"input_tokens"`
	OutputTokens int64    `json:"output_tokens"`
	CachedTokens int64    `json:"cached_tokens" doc:"Input tokens read from the provider's cache, included in input_tokens"`
	CostUSD      *float64 `json:"cost_usd,omitempty"`
	CostSource   string   `json:"cost_source" enum:",reported,estimated" doc:"Reported by the provider or estimated from a price. Empty when that is unknown."`
}

type WorkflowAICost struct {
	Calls     int     `json:"calls"`
	Unpriced  int     `json:"unpriced" doc:"Calls with an unknown cost, not part of cost_usd"`
	Estimated bool    `json:"estimated" doc:"Whether any part of cost_usd is an estimate"`
	CostUSD   float64 `json:"cost_usd"`
}

// The aggregate matches the fields of WorkflowAICost.
const aiCostColumns = "count(*) AS calls, count(*) - count(cost_usd) AS unpriced, coalesce(bool_or(cost_source = 'estimated'), false) AS estimated, coalesce(sum(cost_usd), 0) AS cost_usd"

func (r usageRecord) call() WorkflowAICall {
	step, suffix, _ := strings.Cut(r.StepID, "#")
	round, _ := strconv.Atoi(suffix)
	return WorkflowAICall{StepID: step, Round: round, Model: r.Model, State: r.State, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CachedTokens: r.CachedTokens, CostUSD: r.CostUSD, CostSource: r.CostSource}
}

func (s *Service) runAICalls(ctx context.Context, runID string) ([]WorkflowAICall, error) {
	var records []usageRecord
	if err := s.db.NewSelect().Model(&records).Where("run_id = ?", runID).Order("created_at", "id").Scan(ctx); err != nil {
		return nil, err
	}
	calls := make([]WorkflowAICall, len(records))
	for i, record := range records {
		calls[i] = record.call()
	}
	return calls, nil
}

func (s *Service) runAICosts(ctx context.Context, runIDs []string) (map[string]WorkflowAICost, error) {
	costs := make(map[string]WorkflowAICost, len(runIDs))
	if len(runIDs) == 0 {
		return costs, nil
	}
	var rows []struct {
		RunID string
		WorkflowAICost
	}
	if err := s.db.NewSelect().Model((*usageRecord)(nil)).Column("run_id").ColumnExpr(aiCostColumns).Where("run_id IN (?)", bun.List(runIDs)).Group("run_id").Scan(ctx, &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		costs[row.RunID] = row.WorkflowAICost
	}
	return costs, nil
}

// MonthAICost adds up a workflow's calls in the current UTC month, tests included.
func (s *Service) MonthAICost(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID, workflowID string) (WorkflowAICost, error) {
	var cost WorkflowAICost
	if _, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelRead); err != nil {
		return cost, err
	}
	err := s.db.NewSelect().Model((*usageRecord)(nil)).ColumnExpr(aiCostColumns).
		Where("workspace_id = ? AND workflow_id = ? AND created_at >= ?", workspaceID, workflowID, monthStart(time.Now().UTC())).Scan(ctx, &cost)
	return cost, err
}

func monthStart(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}
