import { expect, it } from 'vitest';
import type { Step, WorkflowData } from './api';
import { recordedRound } from './run-view';

const result = (step_id: string, round: number | undefined, output: WorkflowData) => ({
	step_id,
	kind: 'ai_text',
	name: step_id,
	state: 'succeeded',
	round,
	started_at: '2026-12-28T00:00:00Z',
	inputs: {},
	output
});
const block: Step = {
	id: 'loop',
	name: 'Loop',
	kind: 'repeat',
	inputs: {},
	repeat: { max_rounds: 3, check: 'comparison', on_exhausted: 'continue', start: { fix: 'write' } },
	then: [{ id: 'fix', name: 'Fix', kind: 'ai_text', inputs: {} }]
};
const run = {
	steps: [
		result('write', undefined, { text: 'draft' }),
		result('loop', undefined, {
			round: 2,
			feedback: 'final',
			history: [
				{ round: 1, passed: false, feedback: 'too slow' },
				{ round: 2, passed: true, feedback: 'final' }
			]
		}),
		result('fix', 1, { text: 'first' }),
		result('fix', 2, { text: 'second' })
	]
};

it('shows a step what the block held in the round on screen', () => {
	const data = { write: { text: 'draft' } };
	expect(recordedRound(block, run, 1, data)).toEqual({
		round: 1,
		feedback: '',
		previous: { fix: { text: 'draft' } }
	});
	expect(recordedRound(block, run, 2, data)).toEqual({
		round: 2,
		feedback: 'too slow',
		previous: { fix: { text: 'first' } }
	});
});
