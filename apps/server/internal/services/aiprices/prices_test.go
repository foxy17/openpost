package aiprices

import (
	"strings"
	"testing"

	"github.com/openpost/backend/internal/ai"
	"github.com/stretchr/testify/require"
)

func usd(value float64) *float64 { return &value }

func flat(input, output float64) AIModelRates {
	return AIModelRates{AITokenRates: AITokenRates{Input: input, Output: output}}
}

func TestCostUsesCachedAndLongPromptPrices(t *testing.T) {
	t.Parallel()
	rates := AIModelRates{AITokenRates: AITokenRates{Input: 2, Output: 10, CachedInput: usd(.1), CacheWrite: usd(2.5)}, LongPrompts: []AILongPromptRates{
		{Above: 272_000, AITokenRates: AITokenRates{Input: 4, Output: 15, CachedInput: usd(.2)}},
	}}
	for name, test := range map[string]struct {
		rates AIModelRates
		usage ai.Usage
		want  float64
	}{
		"plain":                           {rates, ai.Usage{InputTokens: 1_000_000 / 10, OutputTokens: 100_000}, .2 + 1},
		"cached tokens are part of input": {rates, ai.Usage{InputTokens: 100_000, CachedTokens: 40_000, CacheWriteTokens: 10_000}, .1 + .004 + .025},
		"at the long prompt limit":        {rates, ai.Usage{InputTokens: 272_000}, .544},
		"above the long prompt limit":     {rates, ai.Usage{InputTokens: 300_000, OutputTokens: 1000, CachedTokens: 100_000}, .8 + .02 + .015},
		"no cached price":                 {flat(2, 10), ai.Usage{InputTokens: 100_000, CachedTokens: 40_000}, .2},
		"more cached than input":          {rates, ai.Usage{InputTokens: 100_000, CachedTokens: 200_000}, .2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.InDelta(t, test.want, test.rates.Cost(test.usage), 1e-9)
		})
	}
}

func TestReadListKeepsOnlyClearMakerPrices(t *testing.T) {
	t.Parallel()
	models, shared, err := readList(strings.NewReader(`{
  "openai": {"models": {
    "sol": {"cost": {"input": 2, "output": 10, "cache_read": 0.1, "cache_write": 2.5, "tiers": [
      {"input": 4, "output": 15, "tier": {"type": "context", "size": 272000}},
      {"input": 9, "output": 9, "tier": {"type": "season", "size": 1}}
    ]}},
    "shared": {"cost": {"input": 1, "output": 1}},
    "free": {"cost": {"input": 0, "output": 0}},
    "negative": {"cost": {"input": -1, "output": 1}},
    "absurd": {"cost": {"input": 1, "output": 1000000}},
    "half": {"cost": {"input": 1}},
    "none": {}
  }},
  "mistral": {"models": {"shared": {"cost": {"input": 3, "output": 3}}}},
  "reseller": {"models": {"sol": {"cost": {"input": 1, "output": 1}}, "theirs": {"cost": {"input": 1, "output": 1}}}}
 }`))
	require.NoError(t, err)
	require.Equal(t, []string{"shared"}, shared)
	require.Equal(t, map[string]listedModel{"sol": {Maker: "openai", Rates: AIModelRates{
		AITokenRates: AITokenRates{Input: 2, Output: 10, CachedInput: usd(.1), CacheWrite: usd(2.5)},
		LongPrompts:  []AILongPromptRates{{Above: 272_000, AITokenRates: AITokenRates{Input: 4, Output: 15}}},
	}}}, models)

	valid := `{"openai": {"models": {"sol": {"cost": {"input": 1, "output": 1}}}}}`
	for _, list := range []string{`{}`, `not json`, valid + `garbage`, valid + `{}`, `{"openai": {"models": {"free": {"cost": {"input": 0, "output": 0}}}}}`} {
		_, _, err := readList(strings.NewReader(list))
		require.Error(t, err)
	}
}
