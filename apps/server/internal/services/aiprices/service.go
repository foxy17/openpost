package aiprices

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/netguard"
	"github.com/uptrace/bun"
)

const (
	// ListURL is public and needs no key. Nothing about this server is sent.
	ListURL = "https://models.dev/api.json"

	SourceReported  = "reported"
	SourceEstimated = "estimated"

	priceFromList = "list"
	priceManual   = "manual"

	syncEvery    = 24 * time.Hour
	retryAfter   = time.Hour
	fetchTimeout = time.Minute
	maxListBytes = 64 << 20
	usedWithin   = 90 * 24 * time.Hour
)

var (
	ErrInvalid = errors.New("enter a model name and its input and output prices")

	releaseDate = regexp.MustCompile(`-(?:\d{4}-\d{2}-\d{2}|\d{8})$`)
)

type Service struct {
	db     bun.IDB
	client *http.Client
	url    string
	now    func() time.Time
}

func New(db bun.IDB) *Service {
	return &Service{db: db, url: ListURL, now: time.Now, client: &http.Client{Timeout: fetchTimeout, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		return netguard.SameHostHTTPSRedirectPolicy(next, via, 3, false)
	}}}
}

// Cost is what the provider charged, or else an estimate. It returns nil when
// neither is known, so an unknown cost never looks free.
func (s *Service) Cost(ctx context.Context, model string, usage ai.Usage) (cost *float64, source string, err error) {
	if usage.CostUSD != nil && !usage.CostEstimated {
		return usage.CostUSD, SourceReported, nil
	}
	if usage.CostUSD != nil {
		cost, source = usage.CostUSD, SourceEstimated
	}
	if usage.InputTokens <= 0 && usage.OutputTokens <= 0 {
		return cost, source, nil
	}
	prices, err := s.prices(ctx, []string{model})
	if err != nil {
		return cost, source, err
	}
	// An adapter's own estimate knows how its endpoint bills. Only the owner's price beats it.
	if found, ok := prices.find(model); ok && (cost == nil || found.Source == priceManual) {
		return new(found.Rates.Cost(usage)), SourceEstimated, nil
	}
	return cost, source, nil
}

type price struct {
	bun.BaseModel `bun:"table:ai_prices"`
	Model         string
	Source        string
	Maker         string
	Rates         AIModelRates `bun:"type:jsonb"`
	UpdatedAt     time.Time
}

type priceKey struct{ source, model string }

type priceTable map[priceKey]price

// find prefers a manual price under any spelling over every listed one.
func (t priceTable) find(model string) (price, bool) {
	names := spellings(model)
	for _, name := range names {
		if found, ok := t[priceKey{priceManual, name.name}]; ok {
			return found, true
		}
	}
	for _, name := range names {
		if found, ok := t[priceKey{priceFromList, name.name}]; ok && (name.maker == "" || name.maker == found.Maker) {
			return found, true
		}
	}
	return price{}, false
}

func (s *Service) prices(ctx context.Context, models []string) (priceTable, error) {
	names := map[string]bool{}
	for _, model := range models {
		for _, name := range spellings(model) {
			names[name.name] = true
		}
	}
	table := priceTable{}
	if len(names) == 0 {
		return table, nil
	}
	var rows []price
	if err := s.db.NewSelect().Model(&rows).Where("model IN (?)", bun.List(slices.Collect(maps.Keys(names)))).Scan(ctx); err != nil {
		return nil, fmt.Errorf("load AI prices: %w", err)
	}
	for _, row := range rows {
		table[priceKey{row.Source, row.Model}] = row
	}
	return table, nil
}

// Run fetches prices once a day until the context ends. Every process may run
// it: the database lets one of them fetch.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(retryAfter)
	defer ticker.Stop()
	for {
		if err := s.SyncIfDue(ctx); err != nil && ctx.Err() == nil {
			log.Printf("AI prices were not updated: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) SyncIfDue(ctx context.Context) error {
	now := s.now().UTC()
	claimed, err := s.db.NewRaw(`INSERT INTO ai_price_sync AS sync (checked_at) VALUES (?)
ON CONFLICT (id) DO UPDATE SET checked_at = EXCLUDED.checked_at
WHERE sync.automatic AND (sync.fetched_at IS NULL OR sync.fetched_at <= ?) AND (sync.checked_at IS NULL OR sync.checked_at <= ?)`,
		now, now.Add(-syncEvery), now.Add(-retryAfter)).Exec(ctx)
	if err != nil {
		return fmt.Errorf("claim AI price update: %w", err)
	}
	if count, err := claimed.RowsAffected(); err != nil || count == 0 {
		return err
	}
	models, shared, err := s.fetch(ctx)
	if err != nil {
		_, saveErr := s.db.NewRaw("UPDATE ai_price_sync SET failed = true").Exec(ctx)
		return errors.Join(err, saveErr)
	}
	rows := make([]price, 0, len(models))
	for name, model := range models {
		rows = append(rows, price{Model: name, Source: priceFromList, Maker: model.Maker, Rates: model.Rates, UpdatedAt: now})
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := save(ctx, tx, rows); err != nil {
			return err
		}
		if len(shared) > 0 {
			if _, err := tx.NewDelete().Model((*price)(nil)).Where("source = ? AND model IN (?)", priceFromList, bun.List(shared)).Exec(ctx); err != nil {
				return err
			}
		}
		_, err := tx.NewRaw("UPDATE ai_price_sync SET failed = false, fetched_at = ?", now).Exec(ctx)
		return err
	})
}

func (s *Service) fetch(ctx context.Context) (map[string]listedModel, []string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch AI price list: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("fetch AI price list: status %d", response.StatusCode)
	}
	return readList(io.LimitReader(response.Body, maxListBytes))
}

func save(ctx context.Context, db bun.IDB, rows []price) error {
	_, err := db.NewInsert().Model(&rows).On("CONFLICT (model, source) DO UPDATE").
		Set("maker = EXCLUDED.maker, rates = EXCLUDED.rates, updated_at = EXCLUDED.updated_at").Exec(ctx)
	return err
}

// SetManual replaces the owner's own price for a model. It wins over the list.
func (s *Service) SetManual(ctx context.Context, model string, rates AIModelRates) error {
	model = strings.TrimSpace(model)
	if model == "" || !rates.valid() {
		return ErrInvalid
	}
	return save(ctx, s.db, []price{{Model: model, Source: priceManual, Rates: rates, UpdatedAt: s.now().UTC()}})
}

func (s *Service) RemoveManual(ctx context.Context, model string) error {
	_, err := s.db.NewRaw("DELETE FROM ai_prices WHERE source = ? AND model = ?", priceManual, strings.TrimSpace(model)).Exec(ctx)
	return err
}

func (s *Service) SetAutomatic(ctx context.Context, automatic bool) error {
	// Turning it on makes a fetch due again. Saving the same choice leaves a running fetch alone.
	_, err := s.db.NewRaw(`INSERT INTO ai_price_sync AS sync (automatic) VALUES (?)
ON CONFLICT (id) DO UPDATE SET automatic = EXCLUDED.automatic,
 checked_at = CASE WHEN sync.automatic = EXCLUDED.automatic THEN sync.checked_at END`, automatic).Exec(ctx)
	return err
}

// AIModelPrice is a model workflows used lately and the price it is costed at.
type AIModelPrice struct {
	Model     string        `json:"model"`
	Calls     int           `json:"calls" doc:"Workflow calls in the last 90 days"`
	Source    string        `json:"source" enum:",list,manual" doc:"Where the price comes from. Empty without a price."`
	Rates     *AIModelRates `json:"rates,omitempty"`
	UpdatedAt *time.Time    `json:"updated_at,omitempty"`
}

type AIPriceStatus struct {
	Automatic bool           `json:"automatic" doc:"Whether public list prices are fetched every day"`
	Failed    bool           `json:"failed" doc:"Whether the last fetch failed. The last good prices stay in use."`
	FetchedAt *time.Time     `json:"fetched_at,omitempty"`
	Fillable  int            `json:"fillable" doc:"Calls this month that have a price now but no cost yet"`
	Models    []AIModelPrice `json:"models" nullable:"false"`
}

func (s *Service) Status(ctx context.Context) (AIPriceStatus, error) {
	// Fetching is on until someone turns it off, so no row yet means automatic.
	status := AIPriceStatus{Automatic: true, Models: []AIModelPrice{}}
	if err := s.db.NewSelect().Table("ai_price_sync").Column("automatic", "failed", "fetched_at").Scan(ctx, &status.Automatic, &status.Failed, &status.FetchedAt); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return status, fmt.Errorf("load AI price status: %w", err)
	}
	// A price set before the model is used is listed too, so it can be removed.
	var used []struct {
		Model string
		Calls int
	}
	if err := s.db.NewRaw(`SELECT model, sum(calls)::int AS calls FROM (
 SELECT model, count(*) AS calls FROM workflow_ai_usage WHERE model <> '' AND created_at >= ? GROUP BY model
 UNION ALL SELECT model, 0 FROM ai_prices WHERE source = ?) AS used GROUP BY model ORDER BY model`,
		s.now().UTC().Add(-usedWithin), priceManual).Scan(ctx, &used); err != nil {
		return status, fmt.Errorf("load used AI models: %w", err)
	}
	models := make([]string, len(used))
	for i, row := range used {
		models[i] = row.Model
	}
	table, err := s.prices(ctx, models)
	if err != nil {
		return status, err
	}
	for _, row := range used {
		model := AIModelPrice{Model: row.Model, Calls: row.Calls}
		if found, ok := table.find(row.Model); ok {
			model.Source, model.Rates, model.UpdatedAt = found.Source, &found.Rates, &found.UpdatedAt
		}
		status.Models = append(status.Models, model)
	}
	slices.SortStableFunc(status.Models, func(a, b AIModelPrice) int {
		return cmp.Or(compareBool(a.Source != "", b.Source != ""), cmp.Compare(b.Calls, a.Calls))
	})
	open, err := s.openCalls(ctx, s.db)
	if err != nil {
		return status, err
	}
	for _, call := range open {
		if _, ok := table.find(call.Model); ok {
			status.Fillable++
		}
	}
	return status, nil
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

type openCall struct {
	ID               string
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CachedTokens     int64
	CacheWriteTokens int64
}

// openCalls are this month's finished calls with tokens but no cost.
func (s *Service) openCalls(ctx context.Context, db bun.IDB) ([]openCall, error) {
	now := s.now().UTC()
	var calls []openCall
	err := db.NewSelect().Table("workflow_ai_usage").
		Column("id", "model", "input_tokens", "output_tokens", "cached_tokens", "cache_write_tokens").
		Where("cost_usd IS NULL AND input_tokens + output_tokens > 0").
		Where("created_at >= ?", time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)).Scan(ctx, &calls)
	if err != nil {
		return nil, fmt.Errorf("load AI calls without a cost: %w", err)
	}
	return calls, nil
}

// FillMonth estimates this month's calls that were made before their model had
// a price. It never changes a cost that is already stored.
func (s *Service) FillMonth(ctx context.Context) (int, error) {
	calls, err := s.openCalls(ctx, s.db)
	if err != nil {
		return 0, err
	}
	models := make([]string, len(calls))
	for i, call := range calls {
		models[i] = call.Model
	}
	table, err := s.prices(ctx, models)
	if err != nil {
		return 0, err
	}
	costs := make([]callCost, 0, len(calls))
	for _, call := range calls {
		if found, ok := table.find(call.Model); ok {
			costs = append(costs, callCost{ID: call.ID, CostUSD: found.Rates.Cost(ai.Usage{InputTokens: call.InputTokens, OutputTokens: call.OutputTokens, CachedTokens: call.CachedTokens, CacheWriteTokens: call.CacheWriteTokens})})
		}
	}
	filled := 0
	for batch := range slices.Chunk(costs, 1000) {
		result, err := s.db.NewRaw(`WITH costs (id, cost_usd) AS (?)
UPDATE workflow_ai_usage AS u SET cost_usd = costs.cost_usd, cost_source = ? FROM costs WHERE u.id = costs.id AND u.cost_usd IS NULL`,
			s.db.NewValues(&batch), SourceEstimated).Exec(ctx)
		if err != nil {
			return filled, fmt.Errorf("store estimated AI costs: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return filled, err
		}
		filled += int(count)
	}
	return filled, nil
}

type callCost struct {
	ID      string  `bun:"type:text"`
	CostUSD float64 `bun:"type:double precision"`
}
