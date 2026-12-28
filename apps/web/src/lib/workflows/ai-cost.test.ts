import { expect, it } from 'vitest';
import type { WorkflowAICall } from '@openpost/query-catalog';
import { costAmount, costSummary, roundCost, stepFacts, stepUsage } from './ai-cost';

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
	expect(stepFacts({ ai_calls: [call] }, step).map(({ value }) => value)).toEqual([
		'sol',
		'12,345',
		'$0.0312 est.'
	]);
});

it('says when a round kept a result this run paid for before', () => {
	expect(stepUsage({ ai_calls: [call] }, { ...step, round: 3, reused: true })).toBe(
		'Kept from the last round'
	);
});

it('gives a block the cost of its own checks, and a round everything in it', () => {
	const check = { ...call, step_id: 'loop', cost_usd: 0.01 };
	const ai_calls = [call, check, { ...check, round: 1 }, { ...call, step_id: 'other' }];
	const block = { ...step, step_id: 'loop', kind: 'repeat', round: undefined, output: {} };
	expect(stepUsage({ ai_calls }, block)).toBe('sol · 24,690 tokens · $0.02 est.');
	expect(stepUsage({ ai_calls }, { ...block, round: 1 })).toBe('sol · 12,345 tokens · $0.01 est.');
	expect(roundCost({ ai_calls }, 2, (id) => id !== 'other')).toBe('$0.0412 est.');
});
