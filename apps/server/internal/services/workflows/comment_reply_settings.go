package workflows

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openpost/backend/internal/idempotency"
	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/services/organizationguard"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/uptrace/bun"
)

const (
	replyDeliveryDefault    = "default"
	replyDeliveryReview     = "review"
	replyDeliveryAutomatic  = "automatic"
	replyContextAdd         = "add"
	replyContextReplace     = "replace"
	defaultReplyDailyLimit  = 50
	maxReplyContextBytes    = 8000
	maxReplyRecentModels    = 10
	commentReplyWorkflow    = "Comment replies"
	recentReplyModelsWindow = 90 * 24 * time.Hour
)

// CommentReplyDefaults apply to every post that does not choose for itself.
type CommentReplyDefaults struct {
	Context    string `json:"context" maxLength:"8000" doc:"What every reply should know: tone, facts and what never to say"`
	Model      string `json:"model" maxLength:"200" doc:"Empty uses the server's model"`
	Delivery   string `json:"delivery" enum:"review,automatic" doc:"review holds each reply in Inbox; automatic sends it"`
	DailyLimit int    `json:"daily_limit" minimum:"1" maximum:"1000"`
	NewPosts   bool   `json:"new_posts" doc:"Posts created from now on start with replies on"`
}

// CommentReplyOverview adds what the settings screen needs to explain them.
type CommentReplyOverview struct {
	CommentReplyDefaults
	Available    bool     `json:"available" doc:"Whether this server has an AI provider for replies"`
	ServerModel  string   `json:"server_model"`
	RecentModels []string `json:"recent_models" nullable:"false" doc:"Models this workspace's automations used lately"`
	Problem      string   `json:"problem,omitempty" doc:"Why new comments are not being read"`
}

// CommentReplySettings are one post's own choices.
type CommentReplySettings struct {
	Enabled     bool   `json:"enabled"`
	Context     string `json:"context" maxLength:"8000"`
	ContextMode string `json:"context_mode" enum:"add,replace" doc:"add keeps the workspace context; replace leaves it out"`
	Model       string `json:"model" maxLength:"200" doc:"Empty uses the workspace default"`
	Delivery    string `json:"delivery" enum:"default,review,automatic"`
}

type CommentReplyPost struct {
	CommentReplySettings
	Defaults CommentReplyOverview `json:"defaults"`
}

type CommentReplyTry struct {
	Comment  string               `json:"comment" minLength:"1" maxLength:"2000"`
	Settings CommentReplySettings `json:"settings"`
}

type commentReplyDefaultsRecord struct {
	bun.BaseModel `bun:"table:comment_reply_defaults"`
	WorkspaceID   string `bun:",pk"`
	WorkflowID    string `bun:",nullzero"`
	Context       string
	Model         string
	Delivery      string
	DailyLimit    int
	NewPostsSince *time.Time
	UpdatedAt     time.Time
}

type commentReplyPostRecord struct {
	bun.BaseModel `bun:"table:comment_reply_posts"`
	PublicationID string `bun:",pk"`
	WorkspaceID   string
	Enabled       bool
	EnabledAt     *time.Time
	Context       string
	ContextMode   string
	Model         string
	Delivery      string
	UpdatedAt     time.Time
}

// repliesSince is the moment from which a post's comments get replies, or nil
// while replies are off. A post without its own row follows the defaults.
func repliesSince(defaults commentReplyDefaultsRecord, post *commentReplyPostRecord, created time.Time) *time.Time {
	if post != nil {
		if post.Enabled {
			return post.EnabledAt
		}
		return nil
	}
	if defaults.NewPostsSince != nil && !created.Before(*defaults.NewPostsSince) {
		return defaults.NewPostsSince
	}
	return nil
}

func (s *Service) CommentReplyDefaults(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID string) (CommentReplyOverview, error) {
	if _, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelRead); err != nil {
		return CommentReplyOverview{}, err
	}
	defaults, err := loadReplyDefaults(ctx, s.db, workspaceID)
	if err != nil {
		return CommentReplyOverview{}, err
	}
	return s.replyOverview(ctx, defaults)
}

func (s *Service) SaveCommentReplyDefaults(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID string, input CommentReplyDefaults) (CommentReplyOverview, error) {
	authority, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelAdminister)
	if err != nil {
		return CommentReplyOverview{}, err
	}
	if err := s.validateReplyChoices(input.Context, input.Model, input.NewPosts); err != nil {
		return CommentReplyOverview{}, err
	}
	if input.Delivery != replyDeliveryReview && input.Delivery != replyDeliveryAutomatic {
		return CommentReplyOverview{}, invalid("choose whether replies wait for approval")
	}
	if input.DailyLimit < 1 || input.DailyLimit > 1000 {
		return CommentReplyOverview{}, invalid("set a daily reply limit between 1 and 1000")
	}
	err = organizationguard.WithWorkspace(ctx, s.db, workspaceID, func(ctx context.Context, tx bun.IDB) error {
		current, err := loadReplyDefaults(ctx, tx, workspaceID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		current.Context, current.Model = strings.TrimSpace(input.Context), strings.TrimSpace(input.Model)
		current.Delivery, current.DailyLimit = input.Delivery, input.DailyLimit
		switch {
		case !input.NewPosts:
			current.NewPostsSince = nil
		case current.NewPostsSince == nil:
			current.NewPostsSince = &now
		}
		return s.storeReplyDefaults(ctx, tx, current, authority, input.NewPosts)
	})
	if err != nil {
		return CommentReplyOverview{}, err
	}
	return s.CommentReplyDefaults(ctx, actor, workspaceID)
}

func (s *Service) CommentReplyPost(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID, publicationID string) (CommentReplyPost, error) {
	if _, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelRead); err != nil {
		return CommentReplyPost{}, err
	}
	publication, err := loadReplyPublication(ctx, s.db, workspaceID, publicationID)
	if err != nil {
		return CommentReplyPost{}, err
	}
	defaults, err := loadReplyDefaults(ctx, s.db, workspaceID)
	if err != nil {
		return CommentReplyPost{}, err
	}
	record, err := loadReplyPost(ctx, s.db, publicationID)
	if err != nil {
		return CommentReplyPost{}, err
	}
	overview, err := s.replyOverview(ctx, defaults)
	if err != nil {
		return CommentReplyPost{}, err
	}
	settings := CommentReplySettings{ContextMode: replyContextAdd, Delivery: replyDeliveryDefault}
	if record != nil {
		settings = CommentReplySettings{Context: record.Context, ContextMode: record.ContextMode, Model: record.Model, Delivery: record.Delivery}
	}
	settings.Enabled = repliesSince(defaults, record, publication.CreatedAt) != nil
	return CommentReplyPost{CommentReplySettings: settings, Defaults: overview}, nil
}

func (s *Service) SaveCommentReplyPost(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID, publicationID string, input CommentReplySettings) (CommentReplyPost, error) {
	authority, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelAdminister)
	if err != nil {
		return CommentReplyPost{}, err
	}
	if err := s.validateReplySettings(input); err != nil {
		return CommentReplyPost{}, err
	}
	if input.Enabled {
		if err := s.checkReplyAccounts(ctx, authority, publicationID); err != nil {
			return CommentReplyPost{}, err
		}
	}
	err = organizationguard.WithWorkspace(ctx, s.db, workspaceID, func(ctx context.Context, tx bun.IDB) error {
		publication, err := loadReplyPublication(ctx, tx, workspaceID, publicationID)
		if err != nil {
			return err
		}
		defaults, err := loadReplyDefaults(ctx, tx, workspaceID)
		if err != nil {
			return err
		}
		previous, err := loadReplyPost(ctx, tx, publicationID)
		if err != nil {
			return err
		}
		if err := s.storeReplyDefaults(ctx, tx, defaults, authority, input.Enabled); err != nil {
			return err
		}
		now := time.Now().UTC()
		record := commentReplyPostRecord{
			PublicationID: publicationID, WorkspaceID: workspaceID, Enabled: input.Enabled,
			Context: strings.TrimSpace(input.Context), ContextMode: input.ContextMode,
			Model: strings.TrimSpace(input.Model), Delivery: input.Delivery, UpdatedAt: now,
		}
		if input.Enabled {
			// Editing a post that already replies must not skip waiting comments.
			record.EnabledAt = cmp.Or(repliesSince(defaults, previous, publication.CreatedAt), &now)
		}
		_, err = tx.NewInsert().Model(&record).On("CONFLICT (publication_id) DO UPDATE").
			Set("enabled = EXCLUDED.enabled, enabled_at = EXCLUDED.enabled_at, context = EXCLUDED.context, context_mode = EXCLUDED.context_mode").
			Set("model = EXCLUDED.model, delivery = EXCLUDED.delivery, updated_at = EXCLUDED.updated_at").Exec(ctx)
		return err
	})
	if err != nil {
		return CommentReplyPost{}, err
	}
	return s.CommentReplyPost(ctx, actor, workspaceID, publicationID)
}

func (s *Service) validateReplySettings(input CommentReplySettings) error {
	if input.ContextMode != replyContextAdd && input.ContextMode != replyContextReplace {
		return invalid("choose how to use the default context")
	}
	if !slices.Contains([]string{replyDeliveryDefault, replyDeliveryReview, replyDeliveryAutomatic}, input.Delivery) {
		return invalid("choose whether replies wait for approval")
	}
	return s.validateReplyChoices(input.Context, input.Model, input.Enabled)
}

func (s *Service) validateReplyChoices(context, model string, enabled bool) error {
	if len(context) > maxReplyContextBytes {
		return invalid("shorten the context to 8000 bytes")
	}
	if _, err := parseAIStepOptions(KindAIText, map[string]any{stepOptionModel: model}); err != nil {
		return invalid(err.Error())
	}
	if enabled && !s.repliesAvailable() {
		return invalid("set up an AI provider before turning on replies")
	}
	return nil
}

func (s *Service) repliesAvailable() bool {
	return s.aiEnabled && s.hasAIProvider(KindAIText)
}

// checkReplyAccounts refuses a post whose Instagram account cannot reply, so
// the switch never shows On for something that will fail.
func (s *Service) checkReplyAccounts(ctx context.Context, authority workspaceaccess.StoredAuthority, publicationID string) error {
	validator, ok := s.actions.(CommentSourceValidator)
	if !ok {
		return nil
	}
	accounts := []string{}
	if err := s.db.NewSelect().Model((*models.Rendition)(nil)).ColumnExpr("DISTINCT rendition.social_account_id").
		Join("JOIN publications AS p ON p.id = rendition.publication_id").
		Where("p.id = ? AND p.workspace_id = ? AND rendition.platform = 'instagram'", publicationID, authority.WorkspaceID).Scan(ctx, &accounts); err != nil {
		return err
	}
	if err := validator.ValidateCommentSource(ctx, authority, Source{Kind: "comment_received", AccountIDs: accounts}, nil); err != nil {
		return invalid(err.Error())
	}
	return nil
}

func (s *Service) replyOverview(ctx context.Context, defaults commentReplyDefaultsRecord) (CommentReplyOverview, error) {
	overview := CommentReplyOverview{
		CommentReplyDefaults: CommentReplyDefaults{Context: defaults.Context, Model: defaults.Model, Delivery: defaults.Delivery, DailyLimit: defaults.DailyLimit, NewPosts: defaults.NewPostsSince != nil},
		Available:            s.repliesAvailable(), ServerModel: s.model, RecentModels: []string{},
	}
	if err := s.db.NewSelect().Model((*usageRecord)(nil)).Column("model").
		Where("workspace_id = ? AND kind = ? AND state = ? AND model <> '' AND created_at >= ?", defaults.WorkspaceID, KindAIText, StateSucceeded, time.Now().UTC().Add(-recentReplyModelsWindow)).
		Group("model").OrderExpr("MAX(created_at) DESC").Limit(maxReplyRecentModels).Scan(ctx, &overview.RecentModels); err != nil {
		return CommentReplyOverview{}, err
	}
	if defaults.WorkflowID == "" {
		return overview, nil
	}
	workflow, err := s.loadWorkflow(ctx, defaults.WorkspaceID, defaults.WorkflowID)
	if err != nil {
		return CommentReplyOverview{}, err
	}
	overview.Problem = workflow.SourceError
	return overview, nil
}

// storeReplyDefaults saves the defaults and their automation. The automation
// runs with the rights of the last person who saved.
func (s *Service) storeReplyDefaults(ctx context.Context, tx bun.IDB, defaults commentReplyDefaultsRecord, authority workspaceaccess.StoredAuthority, activate bool) error {
	now := time.Now().UTC()
	workflow, err := s.ensureReplyWorkflow(ctx, tx, defaults, authority, activate, now)
	if err != nil {
		return err
	}
	defaults.WorkflowID, defaults.UpdatedAt = workflow.ID, now
	_, err = tx.NewInsert().Model(&defaults).On("CONFLICT (workspace_id) DO UPDATE").
		Set("workflow_id = EXCLUDED.workflow_id, context = EXCLUDED.context, model = EXCLUDED.model, delivery = EXCLUDED.delivery").
		Set("daily_limit = EXCLUDED.daily_limit, new_posts_since = EXCLUDED.new_posts_since, updated_at = EXCLUDED.updated_at").Exec(ctx)
	return err
}

func (s *Service) ensureReplyWorkflow(ctx context.Context, tx bun.IDB, defaults commentReplyDefaultsRecord, authority workspaceaccess.StoredAuthority, activate bool, now time.Time) (workflowRecord, error) {
	encodedAuthority, err := json.Marshal(authority)
	if err != nil {
		return workflowRecord{}, err
	}
	if defaults.WorkflowID != "" {
		var record workflowRecord
		update := tx.NewUpdate().Model(&record).Set("authority_json = ?", string(encodedAuthority)).Where("id = ? AND workspace_id = ?", defaults.WorkflowID, defaults.WorkspaceID)
		if activate {
			update = update.Set("enabled = true, source_started_at = CASE WHEN enabled THEN source_started_at ELSE ? END", now)
		}
		err := update.Returning("*").Scan(ctx)
		return record, err
	}
	definition := commentReplyDefinition(replyChoices{Delivery: defaults.Delivery})
	encoded, err := json.Marshal(definition)
	if err != nil {
		return workflowRecord{}, err
	}
	fingerprint, err := idempotency.Hash(definition.Source)
	if err != nil {
		return workflowRecord{}, err
	}
	record := workflowRecord{
		ID: uuid.NewString(), WorkspaceID: defaults.WorkspaceID, Name: commentReplyWorkflow, Revision: 1, PublishedRevision: 1, Enabled: activate,
		DraftJSON: string(encoded), PublishedJSON: string(encoded), AuthorityJSON: string(encodedAuthority),
		SourceFingerprint: fingerprint, SourceInitialized: true, SourcePage: 1, SourceStartedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	_, err = tx.NewInsert().Model(&record).Exec(ctx)
	return record, err
}

func loadReplyDefaults(ctx context.Context, db bun.IDB, workspaceID string) (commentReplyDefaultsRecord, error) {
	record := commentReplyDefaultsRecord{WorkspaceID: workspaceID, Delivery: replyDeliveryReview, DailyLimit: defaultReplyDailyLimit}
	err := db.NewSelect().Model(&record).Where("workspace_id = ?", workspaceID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return record, err
}

func loadReplyPost(ctx context.Context, db bun.IDB, publicationID string) (*commentReplyPostRecord, error) {
	var record commentReplyPostRecord
	err := db.NewSelect().Model(&record).Where("publication_id = ?", publicationID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &record, err
}

func loadReplyPublication(ctx context.Context, db bun.IDB, workspaceID, publicationID string) (models.Publication, error) {
	var publication models.Publication
	err := db.NewSelect().Model(&publication).Where("id = ? AND workspace_id = ?", publicationID, workspaceID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return publication, err
}

// replyWorkflowForTry returns the shared automation, which also keeps the
// record of trial runs. The first trial creates it switched off.
func (s *Service) replyWorkflowForTry(ctx context.Context, authority workspaceaccess.StoredAuthority) (workflowRecord, commentReplyDefaultsRecord, error) {
	var defaults commentReplyDefaultsRecord
	err := organizationguard.WithWorkspace(ctx, s.db, authority.WorkspaceID, func(ctx context.Context, tx bun.IDB) error {
		var err error
		if defaults, err = loadReplyDefaults(ctx, tx, authority.WorkspaceID); err != nil || defaults.WorkflowID != "" {
			return err
		}
		if err = s.storeReplyDefaults(ctx, tx, defaults, authority, false); err != nil {
			return err
		}
		defaults, err = loadReplyDefaults(ctx, tx, authority.WorkspaceID)
		return err
	})
	if err != nil {
		return workflowRecord{}, defaults, err
	}
	workflow, err := s.loadWorkflow(ctx, authority.WorkspaceID, defaults.WorkflowID)
	return workflow, defaults, err
}
