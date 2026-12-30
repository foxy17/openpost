import { describe, expect, it } from 'vitest';
import type { Step } from './api';
import { newStep } from './catalog';
import { canSwitchSave, savedLink, switchSave } from './save-idea';
import { workflowIssues } from './validation';

const draft = (): Step => ({
	id: 'save',
	name: 'Create draft',
	kind: 'create_draft',
	inputs: {
		title: { literal: 'Lighthouse' },
		text: { reference: 'source.body' },
		account_ids: { literal: ['account'] }
	}
});

describe('save idea', () => {
	it('saves a video unless told otherwise', () => {
		const step = newStep('save_idea');
		expect(step.inputs.type).toEqual({ literal: 'video' });
		const issues = workflowIssues({ schema: 1, source: { kind: 'manual' }, steps: [step] });
		expect(issues.map((issue) => issue.field)).toEqual([]);
	});
	it.each([
		[4, []],
		['', []],
		[0, ['delete_after_days']],
		[366, ['delete_after_days']]
	])('checks a limit of %s days', (days, fields) => {
		const step = newStep('save_idea');
		step.inputs.delete_after_days = { literal: days };
		const issues = workflowIssues({ schema: 1, source: { kind: 'manual' }, steps: [step] });
		expect(issues.map((issue) => issue.field)).toEqual(fields);
	});
	it('turns a draft into an idea and back without losing its words', () => {
		const step = draft();
		switchSave(step, 'save_idea');
		expect(step).toMatchObject({
			kind: 'save_idea',
			name: 'Save idea',
			inputs: {
				title: { literal: 'Lighthouse' },
				text: { reference: 'source.body' },
				type: { literal: 'video' }
			}
		});
		// Accounts belong to posts.
		expect(step.inputs.account_ids).toBeUndefined();
		switchSave(step, 'create_draft', { account_ids: { literal: ['account'] } });
		expect(step).toMatchObject({
			kind: 'create_draft',
			name: 'Create draft',
			inputs: {
				title: { literal: 'Lighthouse' },
				text: { reference: 'source.body' },
				account_ids: { literal: ['account'] }
			}
		});
		expect(step.inputs.type).toBeUndefined();
	});
	it('keeps a name the author chose', () => {
		const step = { ...draft(), name: 'Keep the script' };
		switchSave(step, 'save_idea');
		expect(step.name).toBe('Keep the script');
	});
	it('does not switch a draft that later steps use as a post', () => {
		const approval: Step = {
			id: 'review',
			name: 'Review',
			kind: 'approval',
			inputs: { publication_id: { reference: 'save.id' } }
		};
		expect(canSwitchSave([draft()], draft())).toBe(true);
		expect(canSwitchSave([draft(), approval], draft())).toBe(false);
		const script = newStep('python');
		script.inputs.code = { literal: `print('{{${draft().id}.id}}')` };
		expect(canSwitchSave([draft(), script], draft())).toBe(true);
		const copy = draft();
		copy.inputs = { source_publication_id: { literal: 'post' }, source_revision: { literal: 1 } };
		expect(canSwitchSave([copy], copy)).toBe(false);
		expect(canSwitchSave([], newStep('ai_text'))).toBe(false);
	});
	it.each(['url', 'type', 'id'])('does not switch an idea whose %s is used later', (field) => {
		const idea: Step = { ...newStep('save_idea'), id: 'save' };
		const uses = (field: string): Step => ({
			id: 'after',
			name: 'After',
			kind: 'text',
			inputs: { text: { literal: `See {{save.${field}}}` } }
		});
		expect(canSwitchSave([idea, uses(field)], idea)).toBe(false);
		expect(canSwitchSave([idea, uses('text')], idea)).toBe(true);
	});
	it('links a finished step to what it saved', () => {
		const state = 'succeeded';
		const inputs = {};
		expect(
			savedLink({ kind: 'schedule', state, inputs: { publication_id: 'post' }, output: {} })
		).toBe('/publications/post');
		expect(
			savedLink({ kind: 'create_draft', state: 'failed', inputs, output: {} })
		).toBeUndefined();
		expect(savedLink({ kind: 'save_idea', state, inputs, output: { id: 'a b' } })).toBe(
			'/ideas#scratch-a%20b'
		);
		expect(savedLink({ kind: 'create_draft', state, inputs, output: { id: 'post' } })).toBe(
			'/publications/post'
		);
		expect(
			savedLink({ kind: 'save_idea', state, inputs, output: { id: 'preview-x', preview: true } })
		).toBe(undefined);
		expect(savedLink({ kind: 'ai_text', state, inputs, output: { id: 'x' } })).toBeUndefined();
	});
});
