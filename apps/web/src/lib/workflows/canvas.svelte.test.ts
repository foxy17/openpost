import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { commands, page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { QueryClientProvider } from '@tanstack/svelte-query';
import { client, type Workspace } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import { workspaceCtx } from '#lib/stores/workspace.svelte.ts';
import Editor from './editor.svelte';
import type { Run, Step, Workflow } from './api';
import '../../routes/layout.css';

const at = '2026-12-28T00:00:00Z';
const ai = (id: string, model = 'sol'): Step => ({
	id,
	name: id,
	kind: 'ai_text',
	inputs: { text: { literal: 'Say something' }, model: { literal: model } }
});
const web = (id: string): Step => ({
	id,
	name: id,
	kind: 'http_request',
	inputs: { method: { literal: 'GET' }, url: { literal: 'https://example.com' } }
});
const block: Step = {
	id: 'loop',
	name: 'Improve',
	kind: 'repeat',
	repeat: { max_rounds: 3, check: 'comparison', on_exhausted: 'continue', start: { fix: 'write' } },
	inputs: {
		left: { reference: 'check.text' },
		operator: { literal: 'equals' },
		right: { literal: 'ok' },
		feedback: { reference: 'check.text' }
	},
	then: [ai('fix'), ai('check')],
	else: []
};
const steps = [web('one'), web('two'), web('three'), ai('write'), ai('polish', 'astra'), block];
const workflow: Workflow = {
	id: 'flow',
	workspace_id: 'space',
	name: 'Stories',
	description: '',
	enabled: false,
	revision: 1,
	published_revision: 0,
	created_at: at,
	updated_at: at,
	definition: { schema: 1, source: { kind: 'manual' }, steps }
};
const workspace: Workspace = {
	id: 'space',
	name: 'Audit',
	avatar_url: '',
	color: '#f97316',
	created_at: at,
	organization_id: '',
	organization_name: '',
	organization_role: 'owner',
	role: 'admin',
	can_edit: true,
	can_connect: true,
	can_approve: true,
	sso_required: false,
	sso_authenticated: true,
	sso_identity_linked: true,
	review_only_access: false
};
const result = (step_id: string, text: string, round?: number) => ({
	step_id,
	kind: 'ai_text',
	name: step_id,
	state: 'succeeded',
	round,
	started_at: at,
	completed_at: '2026-12-28T00:00:02Z',
	inputs: {},
	output: { text }
});
const run: Run = {
	id: 'run',
	workspace_id: 'space',
	workflow_id: 'flow',
	workflow_name: 'Stories',
	workflow_revision: 1,
	revision: 1,
	created_at: at,
	updated_at: at,
	definition: workflow.definition,
	mode: 'live',
	state: 'succeeded',
	source: {},
	steps: [
		result('write', 'draft'),
		{
			...result('loop', ''),
			kind: 'repeat',
			output: {
				rounds: 2,
				passed: true,
				stopped_by: 'passed',
				history: [
					{ round: 1, passed: false, feedback: 'Too slow' },
					{ round: 2, passed: true, feedback: 'ok' }
				]
			}
		},
		result('fix', 'first try', 1),
		result('check', 'Too slow', 1),
		result('fix', 'second try', 2),
		result('check', 'ok', 2)
	],
	ai_calls: null
};

beforeEach(async () => {
	queryClient.clear();
	localStorage.clear();
	workspaceCtx.currentWorkspace = workspace;
	// SAFETY: The two run queries return these typed fixtures; no other GET matters here.
	vi.spyOn(client, 'GET').mockImplementation(
		async (path) =>
			({
				data:
					path === '/workflow-run-summaries' ? [run] : path === '/workflow-runs/{id}' ? run : [],
				response: new Response()
			}) as never
	);
	await page.viewport(1440, 900);
	const screen = await render(
		Editor,
		{ initial: workflow, accounts: [], connections: [] },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
	screen.container.style.height = '850px';
	await expect.poll(() => card('write')).toBeTruthy();
});
afterEach(() => {
	queryClient.clear();
	workspaceCtx.currentWorkspace = null;
	vi.restoreAllMocks();
});

const card = (id: string) =>
	document.querySelector<HTMLElement>(`.svelte-flow__node[data-id="${id}"] button`)!;
const shiftClick = async (id: string) => {
	await userEvent.keyboard('{Shift>}');
	await userEvent.click(card(id));
	await userEvent.keyboard('{/Shift}');
};

it('shows web requests in a row as one card until it is opened', async () => {
	expect(card('two')).toBeNull();
	await userEvent.click(card('group:one'));
	await expect.poll(() => card('two')).toBeTruthy();
});

it('edits steps selected together, and says where they differ', async () => {
	await userEvent.click(card('write'));
	await expect.element(page.getByRole('dialog', { name: 'write', exact: true })).toBeVisible();
	await shiftClick('polish');
	const panel = page.getByRole('complementary', { name: '2 selected' });
	const model = panel.getByRole('textbox', { name: 'Model' });
	await expect.element(model).toHaveAttribute('placeholder', 'Mixed');
	await model.fill('terra');
	await expect.poll(() => card('write').textContent).toMatch(/terra/);
	expect(card('polish').textContent).toMatch(/terra/);
	await userEvent.keyboard('{Escape}');
	await expect.element(panel).not.toBeInTheDocument();
});

it('forgets the selection when one of its steps goes away', async () => {
	await userEvent.click(card('write'));
	await shiftClick('polish');
	card('write').focus();
	await userEvent.keyboard('{Delete}');
	await expect.poll(() => card('write')).toBeNull();
	await expect.element(page.getByRole('complementary')).not.toBeInTheDocument();
});

it('adds a step after a folded row of web requests', async () => {
	document.querySelector<HTMLElement>('[data-id="group:one"]')!.focus();
	await userEvent.keyboard('{Enter}');
	// The block has a button of this name too. The one for the selection comes last.
	await page.getByRole('button', { name: 'Add step', exact: true }).last().click();
	await page.getByRole('button', { name: /^Wait/ }).click();
	await expect.element(page.getByRole('dialog', { name: 'Wait', exact: true })).toBeVisible();
});

it('wraps neighbours in a block and opens its settings', async () => {
	await page.getByRole('button', { name: 'Select steps', exact: true }).click();
	await userEvent.click(card('write'));
	await expect.element(page.getByRole('button', { name: 'Wrap in Repeat' })).toBeVisible();
	await userEvent.click(card('polish'));
	await page.getByRole('button', { name: 'Wrap in Repeat' }).click();
	await expect.element(page.getByLabelText('Maximum rounds')).toBeVisible();
	await page.getByRole('button', { name: 'Undo', exact: true }).click();
	await expect.poll(() => document.querySelectorAll('.svelte-flow__node-repeat').length).toBe(1);
});

it('selects every step inside a box drawn with Shift', async () => {
	const start = card('write').getBoundingClientRect();
	const end = card('polish').getBoundingClientRect();
	const pane = document.querySelector('.svelte-flow__pane')!;
	const at = (type: string, x: number, y: number) =>
		pane.dispatchEvent(
			new PointerEvent(type, {
				bubbles: true,
				pointerId: 1,
				button: 0,
				buttons: 1,
				isPrimary: true,
				shiftKey: true,
				clientX: x,
				clientY: y
			})
		);
	await userEvent.keyboard('{Shift>}');
	at('pointerdown', start.left - 12, start.top - 12);
	at('pointermove', start.left, start.top);
	at('pointermove', end.right + 6, end.bottom + 6);
	at('pointerup', end.right + 6, end.bottom + 6);
	await userEvent.keyboard('{/Shift}');
	await expect.element(page.getByRole('complementary', { name: '2 selected' })).toBeVisible();
});

it('folds a block to one card and keeps it that way in this browser', async () => {
	await page
		.getByRole('button', { name: /Improve/ })
		.first()
		.click();
	await expect.poll(() => card('fix')).toBeNull();
	expect(localStorage.getItem('openpost-workflow-folds:["space","flow"]')).toBe('{"loop":true}');
});

it('carries the steps of a block along when its title is dragged', async () => {
	const position = (id: string) =>
		document.querySelector(`[data-id="${id}"]`)!.getBoundingClientRect();
	const before = { loop: position('loop'), fix: position('fix'), write: position('write') };
	await commands.dragPointer('.workflow-frame-bar', 60, 40);
	await expect.poll(() => position('loop').x - before.loop.x).toBeGreaterThan(40);
	expect(position('fix').x - before.fix.x).toBeCloseTo(position('loop').x - before.loop.x, 0);
	expect(position('write').x).toBe(before.write.x);
});

it('switches a run between rounds and shows what a step gave in each', async () => {
	await page.getByRole('tab', { name: 'Runs', exact: true }).click();
	await expect.element(page.getByRole('button', { name: 'Round 2', exact: true })).toBeVisible();
	await userEvent.click(card('fix'));
	const output = page.getByRole('region', { name: 'Output', exact: true });
	await expect.element(output.getByText('second try')).toBeVisible();
	await page.getByRole('button', { name: 'Round 1', exact: true }).click();
	await expect.element(output.getByText('first try')).toBeVisible();
	await expect.element(page.getByText('Not passed', { exact: true })).toBeVisible();
	await expect.element(page.getByText('Too slow', { exact: true }).first()).toBeVisible();
});
