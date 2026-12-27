// Package aiprices turns the tokens of an AI call into an estimated cost, using
// list prices published by the model's maker or a price set by the owner.
package aiprices

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/openpost/backend/internal/ai"
)

// maxRate rejects a list that switched units or is simply wrong.
const maxRate = 10_000

// makers publish prices for their own models. Resellers in the same list set
// other prices for the same names.
var makers = []string{
	"alibaba", "anthropic", "cohere", "deepseek", "google", "minimax", "mistral", "moonshotai", "openai", "xai", "zhipuai",
}

// AITokenRates are US dollars per million tokens.
type AITokenRates struct {
	Input       float64  `json:"input" minimum:"0" maximum:"10000" doc:"US dollars per million input tokens"`
	Output      float64  `json:"output" minimum:"0" maximum:"10000" doc:"US dollars per million output tokens"`
	CachedInput *float64 `json:"cached_input,omitempty" minimum:"0" maximum:"10000" doc:"Price of input read from the provider's cache. Uses the input price when empty."`
	CacheWrite  *float64 `json:"cache_write,omitempty" minimum:"0" maximum:"10000" doc:"Price of input written to the provider's cache. Uses the input price when empty."`
}

type AIModelRates struct {
	AITokenRates
	LongPrompts []AILongPromptRates `json:"long_prompts,omitempty" doc:"Prices for a whole call once its input passes a size"`
}

type AILongPromptRates struct {
	Above int64 `json:"above" minimum:"1"`
	AITokenRates
}

// Cost counts cached tokens as part of the input, as providers report them.
func (r AIModelRates) Cost(usage ai.Usage) float64 {
	rates, reached := r.AITokenRates, int64(0)
	for _, long := range r.LongPrompts {
		if usage.InputTokens > long.Above && long.Above > reached {
			rates, reached = long.AITokenRates, long.Above
		}
	}
	cached, written := max(0, usage.CachedTokens), max(0, usage.CacheWriteTokens)
	if cached+written > usage.InputTokens {
		cached, written = 0, 0
	}
	total := float64(usage.InputTokens-cached-written)*rates.Input + float64(usage.OutputTokens)*rates.Output
	total += float64(cached)*rateOr(rates.CachedInput, rates.Input) + float64(written)*rateOr(rates.CacheWrite, rates.Input)
	return total / 1e6
}

func rateOr(rate *float64, fallback float64) float64 {
	if rate == nil {
		return fallback
	}
	return *rate
}

func (r AITokenRates) valid() bool {
	// A model listed for free is usually missing its price.
	if r.Input == 0 && r.Output == 0 {
		return false
	}
	for _, rate := range []float64{r.Input, r.Output, rateOr(r.CachedInput, 0), rateOr(r.CacheWrite, 0)} {
		if math.IsNaN(rate) || rate < 0 || rate > maxRate {
			return false
		}
	}
	return true
}

func (r AIModelRates) valid() bool {
	return r.AITokenRates.valid() && !slices.ContainsFunc(r.LongPrompts, func(long AILongPromptRates) bool { return long.Above < 1 || !long.valid() })
}

type listedModel struct {
	Maker string
	Rates AIModelRates
}

type listedRates struct {
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
}

type listedCost struct {
	listedRates
	Tiers []struct {
		listedRates
		Tier struct {
			Type string `json:"type"`
			Size int64  `json:"size"`
		} `json:"tier"`
	} `json:"tiers"`
}

func (c listedRates) token() AITokenRates {
	// A missing price must not look like a free one.
	return AITokenRates{Input: rateOr(c.Input, -1), Output: rateOr(c.Output, -1), CachedInput: c.CacheRead, CacheWrite: c.CacheWrite}
}

func (c listedCost) rates() AIModelRates {
	rates := AIModelRates{AITokenRates: c.token()}
	for _, tier := range c.Tiers {
		if tier.Tier.Type != "context" {
			continue
		}
		rates.LongPrompts = append(rates.LongPrompts, AILongPromptRates{Above: tier.Tier.Size, AITokenRates: tier.token()})
	}
	return rates
}

// readList returns the prices makers list for their own models. A name listed
// by two makers is returned as shared, because its price would be a guess.
func readList(source io.Reader) (models map[string]listedModel, shared []string, err error) {
	var list map[string]struct {
		Models map[string]struct {
			Cost *listedCost `json:"cost"`
		} `json:"models"`
	}
	decoder := json.NewDecoder(source)
	if err := decoder.Decode(&list); err != nil {
		return nil, nil, fmt.Errorf("read AI price list: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("the AI price list has unexpected content at its end")
	}
	models, listings := map[string]listedModel{}, map[string]int{}
	for _, maker := range makers {
		for name, model := range list[maker].Models {
			listings[name]++
			if model.Cost == nil {
				continue
			}
			if rates := model.Cost.rates(); rates.valid() {
				models[name] = listedModel{Maker: maker, Rates: rates}
			}
		}
	}
	for name, count := range listings {
		if count > 1 {
			delete(models, name)
			shared = append(shared, name)
		}
	}
	if len(models) == 0 {
		return nil, nil, errors.New("the AI price list has no usable prices")
	}
	return models, shared, nil
}

// spelling is one way a model is named in a price table. A maker's prefix only
// matches that maker's own list price.
type spelling struct{ name, maker string }

func spellings(model string) []spelling {
	model = strings.TrimSpace(model)
	found := []spelling{{name: model}}
	if maker, name, prefixed := strings.Cut(model, "/"); prefixed && slices.Contains(makers, maker) {
		found = append(found, spelling{name, maker})
	}
	for _, dated := range slices.Clone(found) {
		if name := releaseDate.ReplaceAllString(dated.name, ""); name != dated.name {
			found = append(found, spelling{name, dated.maker})
		}
	}
	return found
}
