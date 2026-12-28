import { describe, expect, it } from 'vitest';
import type { Run } from './api';
import { repeatRounds, resultsAt, roundsUsed } from './run-facts';

const result = (step_id: string, round?: number, output = {}, state = 'succeeded') => ({
	step_id,
	round,
	kind: 'ai_text',
	name: step_id,
	state,
	inputs: {},
	output,
	started_at: '2026-12-28T00:00:00Z'
});
const history = [
	{ round: 1, passed: false, feedback: 'Too long' },
	{ round: 2, passed: true, feedback: '' }
];
type Output = NonNullable<Run['steps']>[number]['output'];
const run = (state: string, output: Output): Pick<Run, 'steps'> => ({
	steps: [
		result('loop', undefined, output, state),
		result('fix', 1),
		result('verify', 1),
		result('fix', 2),
		result('after')
	]
});

describe('rounds', () => {
	it('lists each finished round with its verdict', () => {
		expect(repeatRounds(run('succeeded', { round: 2, history }), 'loop')).toEqual(history);
	});

	it('adds the round that is still running', () => {
		const rounds = repeatRounds(run('running', { round: 2, history: history.slice(0, 1) }), 'loop');
		expect(rounds).toEqual([history[0], { round: 2, feedback: '' }]);
	});

	it('has none for a block the run never reached or that kept something else', () => {
		expect(repeatRounds({ steps: null }, 'loop')).toEqual([]);
		expect(repeatRounds(run('succeeded', { history: 'x' }), 'loop')).toEqual([]);
	});

	it('shows only the chosen round of a block', () => {
		const { steps } = run('succeeded', {});
		const block = (id: string) => (['fix', 'verify'].includes(id) ? 'loop' : undefined);
		const shown = (rounds: Record<string, number>) =>
			resultsAt(steps, rounds, block).map((item) => `${item.step_id}#${item.round ?? 0}`);
		expect(shown({ loop: 1 })).toEqual(['loop#0', 'fix#1', 'verify#1', 'after#0']);
		// Nothing of round 1 stands in for a step that round 2 has not reached.
		expect(shown({ loop: 2 })).toEqual(['loop#0', 'fix#2', 'after#0']);
		expect(roundsUsed({ steps })).toBe(2);
	});
});
