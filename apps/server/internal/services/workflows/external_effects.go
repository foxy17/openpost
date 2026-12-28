package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/database"
	"github.com/openpost/backend/internal/services/organizationguard"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/uptrace/bun"
)

const decisionMatchThreshold = 0.5

type externalEffectRecord struct {
	bun.BaseModel `bun:"table:workflow_effects"`
	RunID         string `bun:",pk"`
	StepID        string `bun:",pk"`
	WorkspaceID   string
	Kind          string
	State         string
	OutputJSON    string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
type usageRecord struct {
	bun.BaseModel     `bun:"table:workflow_ai_usage"`
	ID                string `bun:",pk"`
	WorkspaceID       string
	UserID            string
	WorkflowID        string
	RunID             string
	StepID            string
	Kind              string
	Model             string
	ProviderRequestID string
	InputTokens       int64
	OutputTokens      int64
	TotalTokens       int64
	CachedTokens      int64
	CacheWriteTokens  int64
	CostUSD           *float64
	CostSource        string
	State             string
	CreatedAt         time.Time
}

// External APIs cannot participate in the checkpoint transaction. Claim the
// effect first and stop uncertain recovery rather than sending a duplicate write.
func (s *Service) externalEffect(ctx context.Context, record runRecord, step Step, inputs map[string]any) (map[string]any, error) {
	if err := s.extendStepLease(ctx, record, step, inputs); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	effect := externalEffectRecord{RunID: record.ID, StepID: step.ID, WorkspaceID: record.WorkspaceID, Kind: step.Kind, State: StateRunning, OutputJSON: "{}", CreatedAt: now, UpdatedAt: now}
	var claimed bool
	err := organizationguard.WithWorkspace(ctx, s.db, record.WorkspaceID, func(ctx context.Context, tx bun.IDB) error {
		active, err := tx.NewSelect().Model((*runRecord)(nil)).Where("id = ? AND state = ? AND lease_token = ?", record.ID, StateRunning, record.LeaseToken).Exists(ctx)
		if err != nil {
			return err
		}
		if !active {
			return ErrState
		}
		result, err := tx.NewInsert().Model(&effect).On("CONFLICT DO NOTHING").Exec(ctx)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		claimed = n == 1
		return err
	})
	if err != nil {
		return nil, err
	}
	if !claimed {
		if err := s.db.NewSelect().Model(&effect).Where("run_id = ? AND step_id = ?", record.ID, step.ID).Scan(ctx); err != nil {
			return nil, err
		}
		if effect.State != StateSucceeded {
			return nil, errors.New("this external step was interrupted or failed; inspect its previous outcome before starting another run")
		}
		var output map[string]any
		err := json.Unmarshal([]byte(effect.OutputJSON), &output)
		return output, err
	}
	var output map[string]any
	switch step.Kind {
	case KindHTTP:
		output, err = s.request(ctx, record.WorkspaceID, record.ID+":"+step.ID, inputs)
	case KindPython:
		output, err = s.runPython(ctx, inputs)
	case KindAIText, KindAIDecision, KindAIRouter:
		output, err = s.generate(ctx, record, step, inputs)
	default:
		err = errors.New("unsupported external effect")
	}
	state := StateSucceeded
	if err != nil {
		state = StateFailed
	}
	encoded, encodeErr := json.Marshal(output)
	if encodeErr != nil {
		return nil, encodeErr
	}
	_, saveErr := s.db.NewUpdate().Model(&effect).Set("state = ?, output_json = ?, updated_at = ?", state, string(database.StripJSONNUL(encoded)), time.Now().UTC()).WherePK().Exec(ctx)
	if saveErr != nil {
		return nil, saveErr
	}
	return output, err
}

func (s *Service) hasAIProvider(kind string) bool {
	switch kind {
	case KindAIRouter:
		return s.evaluator != nil
	case KindAIDecision:
		return s.decider != nil
	default:
		return s.generator != nil
	}
}

func (s *Service) generate(ctx context.Context, record runRecord, step Step, inputs map[string]any) (map[string]any, error) {
	if !s.hasAIProvider(step.Kind) {
		return nil, errors.New("configure an AI provider before using this node")
	}
	var authority workspaceaccess.StoredAuthority
	if err := json.Unmarshal([]byte(record.AuthorityJSON), &authority); err != nil {
		return nil, err
	}
	options, err := parseAIStepOptions(step.Kind, inputs)
	if err != nil {
		return nil, err
	}
	model := s.model
	if options.Model != "" {
		model = options.Model
	}
	if step.Kind == KindAIDecision || step.Kind == KindAIRouter {
		model = s.decisionModel
	}
	usage := usageRecord{ID: record.ID + ":" + step.ID, WorkspaceID: record.WorkspaceID, UserID: authority.UserID, WorkflowID: record.WorkflowID, RunID: record.ID, StepID: step.ID, Kind: step.Kind, Model: model, State: StateRunning, CreatedAt: time.Now().UTC()}
	if err := s.reserveAIUsage(ctx, &usage); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, options.Timeout)
	defer cancel()
	result, output, err := s.generateOutput(ctx, step, usage, inputs, options)
	if result.Model != "" {
		usage.Model = result.Model
	}
	usage.ProviderRequestID = result.RequestID
	usage.InputTokens = max(0, result.Usage.InputTokens)
	usage.OutputTokens = max(0, result.Usage.OutputTokens)
	usage.TotalTokens = max(0, result.Usage.TotalTokens)
	usage.CachedTokens = max(0, result.Usage.CachedTokens)
	usage.CacheWriteTokens = max(0, result.Usage.CacheWriteTokens)
	s.setCost(ctx, &usage, result.Usage)
	if err != nil {
		usage.State = StateFailed
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("AI generation timed out after %g seconds; raise this step's timeout or use a faster model", options.Timeout.Seconds())
		} else {
			err = errors.New("AI generation failed; check the provider configuration and usage")
		}
		output = nil
	} else {
		usage.State = StateSucceeded
		output["usage"] = map[string]any{"model": usage.Model, "input_tokens": usage.InputTokens, "output_tokens": usage.OutputTokens, "total_tokens": usage.TotalTokens, "cached_tokens": usage.CachedTokens, "cost_usd": usage.CostUSD, "cost_source": usage.CostSource}
	}
	// Persist even when a provider call failed or its response cannot be parsed.
	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelWrite()
	if _, saveErr := s.db.NewUpdate().Model(&usage).WherePK().Exec(writeCtx); saveErr != nil {
		return nil, saveErr
	}
	return output, err
}

// setCost has its own short time limit: a pricing problem leaves the cost
// unknown and never fails a step that already ran.
func (s *Service) setCost(ctx context.Context, record *usageRecord, usage ai.Usage) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	charged := usage.CostUSD
	if charged != nil && (*charged < 0 || math.IsNaN(*charged) || math.IsInf(*charged, 0)) {
		charged = nil
	}
	cost, source, err := s.prices.Cost(ctx, record.Model, ai.Usage{
		InputTokens: record.InputTokens, OutputTokens: record.OutputTokens, CachedTokens: record.CachedTokens, CacheWriteTokens: record.CacheWriteTokens,
		CostUSD: charged, CostEstimated: usage.CostEstimated,
	})
	if err != nil {
		log.Printf("price workflow AI call %s: %v", record.ID, err)
	}
	record.CostUSD, record.CostSource = cost, source
}

func (s *Service) reserveAIUsage(ctx context.Context, usage *usageRecord) error {
	if !s.aiEnabled {
		return errors.New("workflow AI is disabled")
	}
	return organizationguard.WithWorkspace(ctx, s.db, usage.WorkspaceID, func(ctx context.Context, tx bun.IDB) error {
		if s.aiMonthlyCalls > 0 {
			count, err := monthlyAICalls(ctx, tx, usage.WorkspaceID, usage.CreatedAt)
			if err != nil {
				return err
			}
			if count >= s.aiMonthlyCalls {
				return errors.New("workspace workflow AI monthly call limit reached")
			}
		}
		_, err := tx.NewInsert().Model(usage).Exec(ctx)
		return err
	})
}

func monthlyAICalls(ctx context.Context, db bun.IDB, workspaceID string, now time.Time) (int64, error) {
	month := monthStart(now)
	count, err := db.NewSelect().Model((*usageRecord)(nil)).Where("workspace_id = ? AND created_at >= ? AND created_at < ?", workspaceID, month, month.AddDate(0, 1, 0)).Count(ctx)
	return int64(count), err
}

func (s *Service) generateOutput(ctx context.Context, step Step, usage usageRecord, inputs map[string]any, options aiStepOptions) (ai.GenerateResult, map[string]any, error) {
	model := usage.Model
	if step.Kind == KindAIRouter {
		return s.routeAI(ctx, step, usage, inputs)
	}
	if step.Kind == KindAIDecision {
		decision, decisionErr := s.decider.Decide(ctx, ai.DecisionRequest{Model: model, Input: textInput(inputs, "text"), Criteria: textInput(inputs, "instructions")})
		result := ai.GenerateResult{Model: decision.Model, RequestID: decision.RequestID, Usage: decision.Usage}
		err := decisionErr
		if err == nil && (math.IsNaN(decision.Probability) || math.IsInf(decision.Probability, 0) || decision.Probability < 0 || decision.Probability > 1) {
			err = errors.New("invalid decision probability")
		}
		// Retain reason for saved bindings. Jev reports evidence as a probability,
		// not a generated explanation.
		output := map[string]any{"matched": decision.Probability >= decisionMatchThreshold, "probability": decision.Probability, "reason": ""}
		return result, output, err
	}
	result, err := s.generator.Generate(ctx, ai.GenerateRequest{Model: model, SystemPrompt: textInput(inputs, "instructions"), UserPrompt: textInput(inputs, "text"), MaxOutputTokens: options.MaxOutputTokens, ReasoningEffort: options.ReasoningEffort, Timeout: options.Timeout})
	return result, map[string]any{"text": result.Text}, err
}
