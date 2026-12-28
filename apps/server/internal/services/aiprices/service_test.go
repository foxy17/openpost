package aiprices

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/testdb"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

const list = `{"openai": {"models": {"sol": {"cost": {"input": 2, "output": 10}}}}}`

type source struct {
	body    atomic.Pointer[string]
	fetches atomic.Int32
}

func (s *source) set(body string) { s.body.Store(&body) }

// newService reads its list from a server the test controls.
func newService(t *testing.T) (*Service, *source, *bun.DB, *time.Time) {
	t.Helper()
	db := testdb.New(t)
	prices := &source{}
	prices.set(list)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		prices.fetches.Add(1)
		if body := *prices.body.Load(); body != "" {
			_, _ = w.Write([]byte(body))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)
	now := time.Date(2026, 12, 28, 6, 0, 0, 0, time.UTC)
	service := New(db)
	service.url = server.URL
	service.now = func() time.Time { return now }
	return service, prices, db, &now
}

func cost(t *testing.T, service *Service, model string) *float64 {
	t.Helper()
	usage := ai.Usage{InputTokens: 100_000, OutputTokens: 10_000}
	result, source, err := service.Cost(t.Context(), model, usage)
	require.NoError(t, err)
	require.Equal(t, result != nil, source == SourceEstimated)
	return result
}

func TestPricesAreFetchedOnceADayAndSurviveAFailure(t *testing.T) {
	t.Parallel()
	service, prices, _, now := newService(t)
	require.Nil(t, cost(t, service, "sol"), "an unknown price is not zero")

	require.NoError(t, service.SyncIfDue(t.Context()))
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.EqualValues(t, 1, prices.fetches.Load())
	for _, model := range []string{"sol", "openai/sol", "sol-2026-11-17"} {
		require.InDelta(t, .3, *cost(t, service, model), 1e-9, model)
	}
	for _, model := range []string{"other/sol", "mistral/sol", "sol-mini", ""} {
		require.Nil(t, cost(t, service, model), model)
	}

	fetched := *now
	*now = now.Add(25 * time.Hour)
	prices.set("")
	require.Error(t, service.SyncIfDue(t.Context()))
	require.InDelta(t, .3, *cost(t, service, "sol"), 1e-9)
	status, err := service.Status(t.Context())
	require.NoError(t, err)
	require.True(t, status.Automatic)
	require.True(t, status.Failed)
	require.Equal(t, fetched, status.FetchedAt.UTC())

	// A failure is tried again after an hour, not on every tick.
	*now = now.Add(10 * time.Minute)
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.EqualValues(t, 2, prices.fetches.Load())
	*now = now.Add(time.Hour)
	prices.set(`{"openai": {"models": {"terra": {"cost": {"input": 4, "output": 20}}}}}`)
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.InDelta(t, .6, *cost(t, service, "terra"), 1e-9)
	require.InDelta(t, .3, *cost(t, service, "sol"), 1e-9, "a model that left the list keeps its last price")
	status, err = service.Status(t.Context())
	require.NoError(t, err)
	require.False(t, status.Failed)
}

func TestAPriceTwoMakersListIsForgotten(t *testing.T) {
	t.Parallel()
	service, prices, _, now := newService(t)
	require.NoError(t, service.SyncIfDue(t.Context()))
	*now = now.Add(25 * time.Hour)
	prices.set(`{"openai": {"models": {"sol": {"cost": {"input": 2, "output": 10}}, "terra": {"cost": {"input": 1, "output": 1}}}}, "mistral": {"models": {"sol": {}}}}`)
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.Nil(t, cost(t, service, "sol"))
	require.NotNil(t, cost(t, service, "terra"))
}

func TestCostPrefersTheChargeThenTheOwnersPrice(t *testing.T) {
	t.Parallel()
	service, _, _, _ := newService(t)
	require.NoError(t, service.SyncIfDue(t.Context()))
	usage := ai.Usage{InputTokens: 100_000, CostUSD: usd(7)}
	result, source, err := service.Cost(t.Context(), "sol", usage)
	require.NoError(t, err)
	require.InDelta(t, 7, *result, 1e-9)
	require.Equal(t, SourceReported, source)

	// Some adapters know how their endpoint bills, which beats a general list.
	usage.CostEstimated = true
	result, source, err = service.Cost(t.Context(), "sol", usage)
	require.NoError(t, err)
	require.InDelta(t, 7, *result, 1e-9)
	require.Equal(t, SourceEstimated, source)

	require.NoError(t, service.SetManual(t.Context(), "sol", flat(1, 1)))
	result, _, err = service.Cost(t.Context(), "sol", usage)
	require.NoError(t, err)
	require.InDelta(t, .1, *result, 1e-9)
}

func TestSavingTheSameSettingKeepsTheRunningFetch(t *testing.T) {
	t.Parallel()
	service, prices, _, _ := newService(t)
	prices.set("")
	require.Error(t, service.SyncIfDue(t.Context()))
	require.NoError(t, service.SetAutomatic(t.Context(), true))
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.EqualValues(t, 1, prices.fetches.Load())
}

func TestPricesCanBeTurnedOffBeforeTheFirstFetch(t *testing.T) {
	t.Parallel()
	service, prices, _, _ := newService(t)
	status, err := service.Status(t.Context())
	require.NoError(t, err)
	require.True(t, status.Automatic)
	require.NoError(t, service.SetAutomatic(t.Context(), false))
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.Zero(t, prices.fetches.Load())
	status, err = service.Status(t.Context())
	require.NoError(t, err)
	require.False(t, status.Automatic)
}

func TestManualPriceWinsUntilItIsRemoved(t *testing.T) {
	t.Parallel()
	service, prices, _, now := newService(t)
	require.NoError(t, service.SetManual(t.Context(), "sol", flat(1, 1)))
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.InDelta(t, .11, *cost(t, service, "sol"), 1e-9)
	require.InDelta(t, .11, *cost(t, service, "openai/sol"), 1e-9)
	require.NoError(t, service.RemoveManual(t.Context(), "sol"))
	require.InDelta(t, .3, *cost(t, service, "sol"), 1e-9)

	require.ErrorIs(t, service.SetManual(t.Context(), " ", flat(1, 1)), ErrInvalid)
	require.ErrorIs(t, service.SetManual(t.Context(), "sol", flat(-1, 1)), ErrInvalid)

	require.NoError(t, service.SetAutomatic(t.Context(), false))
	*now = now.Add(48 * time.Hour)
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.EqualValues(t, 1, prices.fetches.Load())
	require.NoError(t, service.SetAutomatic(t.Context(), true))
	require.NoError(t, service.SyncIfDue(t.Context()))
	require.EqualValues(t, 2, prices.fetches.Load())
}

func TestFillingPricesThisMonthsCallsOnly(t *testing.T) {
	t.Parallel()
	service, _, db, now := newService(t)
	_, err := db.ExecContext(t.Context(), `INSERT INTO organizations(id,name,created_by) VALUES('org','Org','user');
INSERT INTO workspaces(id,organization_id,name) VALUES('ws','org','Studio')`)
	require.NoError(t, err)
	add := func(id, model string, cost *float64, tokens int, at time.Time) {
		t.Helper()
		source := ""
		if cost != nil {
			source = SourceReported
		}
		_, err := db.ExecContext(t.Context(), `INSERT INTO workflow_ai_usage
(id,workspace_id,user_id,workflow_id,run_id,step_id,kind,model,input_tokens,output_tokens,total_tokens,cost_usd,cost_source,state,created_at)
VALUES (?,'ws','user','flow','run',?,'ai_text',?,?,0,?,?,?,'succeeded',?)`, id, id, model, tokens, tokens, cost, source, at)
		require.NoError(t, err)
	}
	add("open", "sol", nil, 100_000, *now)
	add("reported", "sol", usd(9), 100_000, *now)
	add("unknown", "mystery", nil, 100_000, *now)
	add("no-tokens", "sol", nil, 0, *now)
	add("last-month", "sol", nil, 100_000, now.AddDate(0, -1, 0))

	status, err := service.Status(t.Context())
	require.NoError(t, err)
	require.Equal(t, 0, status.Fillable)
	require.Len(t, status.Models, 2)
	require.Empty(t, status.Models[0].Source)

	require.NoError(t, service.SyncIfDue(t.Context()))
	status, err = service.Status(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, status.Fillable)
	require.Equal(t, "mystery", status.Models[0].Model, "models without a price come first")
	require.Equal(t, "list", status.Models[1].Source)
	filled, err := service.FillMonth(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, filled)

	var rows []struct {
		ID         string
		CostUSD    *float64
		CostSource string
	}
	require.NoError(t, db.NewRaw("SELECT id,cost_usd,cost_source FROM workflow_ai_usage ORDER BY id").Scan(t.Context(), &rows))
	costs := map[string]*float64{}
	for _, row := range rows {
		costs[row.ID] = row.CostUSD
	}
	require.InDelta(t, .2, *costs["open"], 1e-9)
	require.InDelta(t, 9, *costs["reported"], 1e-9)
	for _, id := range []string{"unknown", "no-tokens", "last-month"} {
		require.Nil(t, costs[id], id)
	}
}
