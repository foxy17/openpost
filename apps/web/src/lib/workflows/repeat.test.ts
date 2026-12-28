import { describe, expect, it } from 'vitest';
import type { Definition, Step } from './api';
import { availableReferences, newStep } from './catalog';
import { workflowGraph } from './graph';
import { duplicateStep } from './operations';
import {
	canWrap,
	enclosingRepeat,
	newRepeat,
	redoReferences,
	roundData,
	tidyRepeats,
	wrapInRepeat
} from './repeat';
import { workflowReadiness } from './readiness';
import { workflowIssues } from './validation';

const text = (id: string, value: string): Step => ({
	id,
	name: id,
	kind: 'ai_text',
	inputs: { text: { literal: value } }
});

/** Fixes a draft, then checks it, until the check says ok. */
function definition(edit: (loop: Step) => void = () => {}): Definition {
	const loop: Step = {
		id: 'loop',
		name: 'Fix, then verify',
		kind: 'repeat',
		repeat: {
			max_rounds: 3,
			check: 'comparison',
			on_exhausted: 'continue',
			start: { fix: 'write' }
		},
		inputs: {
			left: { reference: 'verify.text' },
			operator: { literal: 'equals' },
			right: { literal: 'ok' },
			feedback: { reference: 'verify.text' }
		},
		then: [
			text('fix', '{{loop.round}} {{loop.previous.fix.text}} {{loop.feedback}}'),
			text('verify', 'Check {{fix.text}}')
		],
		else: []
	};
	edit(loop);
	return {
		schema: 1,
		source: { kind: 'manual' },
		steps: [text('write', 'Write it'), loop, text('after', '{{fix.text}} {{loop.passed}}')]
	};
}
const values = (def: Definition, id: string) =>
	availableReferences(def.steps ?? [], id).map((item) => item.value);

describe('repeat references', () => {
	it('gives the repeated steps the round, the notes and the last result', () => {
		const inside = values(definition(), 'fix');
		expect(inside).toEqual(
			expect.arrayContaining(['loop.round', 'loop.feedback', 'loop.previous.fix.text'])
		);
		// Nothing stands in for these in the first round.
		expect(inside).not.toContain('loop.previous.verify.text');
		expect(inside).not.toContain('verify.text');
	});
	it('checks each round with what that round gave', () => {
		expect(values(definition(), 'loop')).toEqual(
			expect.arrayContaining(['write.text', 'fix.text', 'verify.text', 'loop.round'])
		);
	});
	it('gives later steps the final round and the verdict only', () => {
		const later = values(definition(), 'after');
		expect(later).toEqual(
			expect.arrayContaining(['fix.text', 'loop.passed', 'loop.rounds', 'loop.feedback'])
		);
		expect(later).not.toContain('loop.round');
		expect(later).not.toContain('loop.previous.fix.text');
	});
	it('lets a redo rule read every step of the last round', () => {
		const def = definition();
		const references = redoReferences(
			def.steps![1],
			availableReferences(def.steps ?? [], 'fix')
		).map((item) => item.value);
		expect(references).toEqual(
			expect.arrayContaining(['loop.previous.fix.text', 'loop.previous.verify.text'])
		);
	});
	it('keeps this round’s results out of redo rules', () => {
		const def = definition();
		const values = redoReferences(
			def.steps![1],
			availableReferences(def.steps ?? [], 'verify')
		).map((item) => item.value);
		expect(values).toContain('write.text');
		expect(values).not.toContain('fix.text');
	});
});

describe('repeat checks', () => {
	const issues = (edit?: (loop: Step) => void) =>
		workflowIssues(definition(edit)).map(({ node, field }) => `${node}.${field}`);

	it('accepts a finished block', () => expect(issues()).toEqual([]));
	it.each<[string, (loop: Step) => void, string]>([
		['has no steps', (loop) => (loop.then = []), 'loop.then'],
		['has no check', (loop) => (loop.inputs.left = { literal: '' }), 'loop.left'],
		[
			'needs steps for its ending',
			(loop) => (loop.repeat!.on_exhausted = 'steps'),
			'loop.on_exhausted'
		],
		['has no settings', (loop) => delete loop.repeat, 'loop.max_rounds'],
		['has too many rounds', (loop) => (loop.repeat!.max_rounds = 9), 'loop.max_rounds'],
		['starts from a deleted step', (loop) => (loop.repeat!.start = { fix: 'gone' }), 'loop.start'],
		[
			'has an unfinished redo rule',
			(loop) => (loop.then![0].redo_when = { left: { literal: 'a' } }),
			'fix.redo-operator'
		]
	])('finds a block that %s', (_name, edit, issue) => expect(issues(edit)).toContain(issue));
	it('asks for a question when AI decides', () => {
		expect(
			issues((loop) => {
				loop.repeat!.check = 'ai_decision';
				loop.inputs = { text: { reference: 'verify.text' } };
			})
		).toEqual(['loop.instructions']);
	});
	it('says when the check needs AI that is not set up', () => {
		const def = definition((loop) => (loop.then = []));
		const needsAI = () => workflowReadiness(def, { aiAvailable: false }).map((item) => item.node);
		expect(needsAI()).not.toContain('loop');
		def.steps![1].repeat!.check = 'ai_decision';
		expect(needsAI()).toContain('loop');
	});
	it('starts a new block with safe settings and nothing filled in', () => {
		const step = newStep('repeat');
		expect(step).toMatchObject({
			repeat: { max_rounds: 3, check: 'comparison', on_exhausted: 'continue' },
			then: [],
			else: []
		});
	});
});

describe('repeat editing', () => {
	it('knows which steps are repeated', () => {
		const { steps } = definition((loop) => {
			loop.repeat!.on_exhausted = 'steps';
			loop.else = [text('warn', 'Warn')];
		});
		expect(enclosingRepeat(steps, 'verify')?.id).toBe('loop');
		for (const id of ['write', 'loop', 'warn', 'after'])
			expect(enclosingRepeat(steps, id)).toBeUndefined();
	});
	it('drops rules that no longer apply after a step moves out', () => {
		const def = definition();
		const loop = def.steps![1];
		const [fix] = loop.then!.splice(0, 1);
		fix.redo_when = { left: { literal: 'a' } };
		def.steps!.push(fix);
		tidyRepeats(def.steps);
		expect(fix.redo_when).toBeUndefined();
		expect(loop.repeat!.start).toEqual({});
	});
	it('drops a first-round step that was deleted', () => {
		const def = definition();
		def.steps!.shift();
		tidyRepeats(def.steps);
		expect(def.steps![0].repeat!.start).toEqual({});
	});
	it('keeps a copied block independent of the original', () => {
		const copy = duplicateStep(
			definition((loop) => {
				loop.then![1].redo_when = { left: { reference: 'loop.previous.fix.text' } };
			}).steps![1]
		);
		const [fix, verify] = copy.then!;
		expect(copy.repeat!.start).toEqual({ [fix.id]: 'write' });
		expect(fix.inputs.text.literal).toBe(
			`{{${copy.id}.round}} {{${copy.id}.previous.${fix.id}.text}} {{${copy.id}.feedback}}`
		);
		expect(verify.redo_when!.left.reference).toBe(`${copy.id}.previous.${fix.id}.text`);
	});
	it('copies a branch together with its first-round step', () => {
		const { steps } = definition();
		const branch: Step = {
			id: 'if',
			name: 'If',
			kind: 'condition',
			inputs: {},
			then: steps!.slice(0, 2),
			else: []
		};
		const [write, loop] = duplicateStep(branch).then!;
		expect(loop.repeat!.start).toEqual({ [loop.then![0].id]: write.id });
	});
	it('rewrites only paths that belong to the copied block', () => {
		const { steps } = definition((loop) => {
			loop.then![1].inputs.text = { reference: 'loop.previous["fix"].text' };
		});
		const loop = duplicateStep(steps![1]);
		expect(loop.then![1].inputs.text.reference).toBe(
			`${loop.id}.previous.${loop.then![0].id}.text`
		);
		// A copy of one repeated step still reads the original's last result.
		expect(duplicateStep(steps![1].then![0]).inputs.text.literal).toBe(
			'{{loop.round}} {{loop.previous.fix.text}} {{loop.feedback}}'
		);
		const draft = text('draft', '{{source.previous.draft.text}}');
		expect(duplicateStep(draft).inputs.text.literal).toBe('{{source.previous.draft.text}}');
	});
	it('tests a repeated step with the values of a first round', () => {
		expect(roundData(definition().steps![1], { write: { text: 'draft' } })).toEqual({
			round: 1,
			feedback: '',
			previous: { fix: { text: 'draft' } }
		});
	});
});

describe('repeat canvas', () => {
	it('names both ways out of a block', () => {
		const labels = (def: Definition) =>
			workflowGraph(def)
				.nodes.find((node) => node.id === 'loop')
				?.routes?.map((route) => route.label);
		expect(labels(definition())).toEqual(['Each round']);
		expect(labels(definition((loop) => (loop.repeat!.on_exhausted = 'steps')))).toEqual([
			'Each round',
			'When rounds run out'
		]);
	});
	it('shows the state of the latest round', () => {
		const run = {
			steps: [
				{ step_id: 'fix', state: 'succeeded', round: 1 },
				{ step_id: 'fix', state: 'failed', round: 2 }
			]
		};
		expect(workflowGraph(definition(), run).nodes.find((node) => node.id === 'fix')?.state).toBe(
			'failed'
		);
	});
});

describe('wrapping steps in a block', () => {
	const steps = (): Step[] => [
		{ id: 'write', kind: 'ai_text', name: 'Write', inputs: {} },
		{ id: 'fix', kind: 'ai_text', name: 'Fix', inputs: {} },
		{ id: 'verify', kind: 'ai_text', name: 'Verify', inputs: {} },
		{ id: 'save', kind: 'create_draft', name: 'Save', inputs: {} }
	];
	const block = (): Step => ({
		id: 'loop',
		kind: 'repeat',
		name: 'Repeat',
		inputs: {},
		repeat: newRepeat()
	});

	it('puts neighbours in authored order, whatever the order they were picked in', () => {
		const list = steps();
		expect(wrapInRepeat(list, ['verify', 'fix'], block())).toBe(true);
		expect(list.map((step) => step.id)).toEqual(['write', 'loop', 'save']);
		expect(list[1].then?.map((step) => step.id)).toEqual(['fix', 'verify']);
	});

	it.each([
		{ why: 'nothing picked', ids: [] },
		{ why: 'a gap', ids: ['write', 'verify'] },
		{ why: 'a step that must run once', ids: ['verify', 'save'] },
		{ why: 'the trigger', ids: ['source', 'write'] }
	])('refuses $why', ({ ids }) => {
		const list = steps();
		expect(canWrap(list, ids)).toBe(false);
		expect(wrapInRepeat(list, ids, block())).toBe(false);
		expect(list).toEqual(steps());
	});

	it('refuses steps that already repeat', () => {
		const list = steps();
		wrapInRepeat(list, ['fix', 'verify'], block());
		expect(canWrap(list, ['fix'])).toBe(false);
		expect(canWrap(list, ['write', 'loop'])).toBe(false);
	});
});
