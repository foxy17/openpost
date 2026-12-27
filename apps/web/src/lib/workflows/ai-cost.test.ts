import { expect, it } from 'vitest';
import type { WorkflowAICall } from '@openpost/query-catalog';
import { costAmount, costSummary, stepUsage } from './ai-cost';

const call: WorkflowAICall = {
	step_id: 'check',
	round: 2,
	model: 'sol',
	state: 'succeeded',
	input_tokens: 12_000,
	output_tokens: 345,
	cached_tokens: 0,
	cost_usd: 0.0312,
	cost_source: 'estimated'
};
const step = {
	step_id: 'check',
	round: 2,
	kind: 'ai_text',
	name: 'Check',
	state: 'succeeded',
	inputs: {},
	output: { usage: { total_tokens: 9 } },
	started_at: '2026-12-28T00:00:00Z'
};

it('never shows an unknown cost as free', () => {
	expect(costAmount(undefined)).toBe('');
	expect(costSummary({ calls: 2, unpriced: 2, estimated: false, cost_usd: 0 })).toBe(
		'Calls without a price: 2'
	);
	expect(costSummary({ calls: 1, unpriced: 0, estimated: false, cost_usd: 0 })).toBe('$0');
	expect(costSummary({ calls: 3, unpriced: 1, estimated: true, cost_usd: 1.5 })).toBe(
		'$1.50 est. · Calls without a price: 1'
	);
});

it('shows what each round used, and says when a result was paid for earlier', () => {
	expect(stepUsage({ ai_calls: [call] }, step)).toBe('sol · 12,345 tokens · $0.0312 est.');
	expect(stepUsage({ ai_calls: [call] }, { ...step, round: 1 })).toBe('Paid for in an earlier run');
	expect(stepUsage({ ai_calls: [] }, { ...step, output: {} })).toBe('');
});
