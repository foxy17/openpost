import { afterEach, beforeEach, expect, it, vi, type MockInstance } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { QueryClientProvider } from '@tanstack/svelte-query';
import { client, type Workspace } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import { workspaceCtx } from '#lib/stores/workspace.svelte.ts';
import Editor from './editor.svelte';
import type { Save, Step, Workflow } from './api';
import '../../routes/layout.css';

const text = (id: string, name: string): Step => ({
	id,
	name,
	kind: 'ai_text',
	inputs: { text: { literal: name } }
});
const initial: Workflow = {
	id: 'story',
	workspace_id: 'workspace-a',
	name: 'Story',
	description: '',
	enabled: false,
	revision: 1,
	published_revision: 0,
	created_at: '2026-12-28T00:00:00Z',
	updated_at: '2026-12-28T00:00:00Z',
	definition: {
		schema: 1,
		source: { kind: 'manual' },
		steps: [
			text('write', 'Write'),
			{
				id: 'loop',
				name: 'Fix, then verify',
				kind: 'repeat',
				repeat: { max_rounds: 3, check: 'comparison', on_exhausted: 'continue', start: {} },
				inputs: {
					left: { reference: 'verify.text' },
					operator: { literal: 'equals' },
					right: { literal: 'ok' }
				},
				then: [text('fix', 'Fix'), text('verify', 'Verify')],
				else: []
			}
		]
	}
};
// SAFETY: The editor reads only the workspace identity and role in these cases.
const workspace = { id: 'workspace-a', name: 'Studio', role: 'admin' } as Workspace;
let put: MockInstance<typeof client.PUT>;

beforeEach(async () => {
	queryClient.clear();
	localStorage.clear();
	workspaceCtx.currentWorkspace = workspace;
	await page.viewport(1440, 900);
	// SAFETY: Only list endpoints are read here, and each accepts an empty list.
	vi.spyOn(client, 'GET').mockResolvedValue({ data: [], response: new Response() } as never);
	put = vi.spyOn(client, 'PUT').mockImplementation(
		async (_path, options) =>
			// SAFETY: Saving answers with the workflow that was sent, one revision later.
			({
				data: { ...initial, ...(options as { body: Save }).body, revision: 2 },
				response: new Response()
			}) as never
	);
});
afterEach(() => {
	workspaceCtx.currentWorkspace = null;
	vi.restoreAllMocks();
});

const card = (id: string) =>
	document.querySelector<HTMLButtonElement>(
		`.svelte-flow__node[data-id="${id}"] button[aria-pressed]`
	);
async function openStep(id: string, name: string) {
	await render(
		Editor,
		{ initial, accounts: [], connections: [] },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
	await expect.poll(() => card(id)).not.toBeNull();
	card(id)!.click();
	return page.getByRole('dialog', { name, exact: true });
}
async function choose(field: string, option: string) {
	await page.getByLabelText(field, { exact: true }).click();
	await page.getByRole('option', { name: option, exact: true }).click();
}
/** The block as it was last sent to the server. */
async function savedBlock(): Promise<Step> {
	await expect.poll(() => put.mock.calls.length, { timeout: 5000 }).toBeGreaterThan(0);
	// SAFETY: The editor only sends workflow saves through PUT.
	const { body } = put.mock.calls.at(-1)![1] as unknown as { body: Save };
	return body.definition.steps![1];
}

it('sets how a block repeats and what its first round starts from', async () => {
	const dialog = await openStep('loop', 'Fix, then verify');
	await choose('Most rounds', '2');
	await choose('When rounds run out', 'Stop the run');
	await dialog.getByRole('group', { name: 'First round' }).getByLabelText('Fix', { exact: true }).click();
	await page.getByRole('option', { name: 'Write', exact: true }).click();
	await expect
		.poll(async () => (await savedBlock()).repeat, { timeout: 5000 })
		.toEqual({
			max_rounds: 2,
			check: 'comparison',
			on_exhausted: 'stop',
			start: { fix: 'write' }
		});
});

it('swaps the comparison for a question when AI checks each round', async () => {
	const dialog = await openStep('loop', 'Fix, then verify');
	await expect.element(dialog.getByRole('textbox', { name: 'Value to check' })).toBeVisible();
	await choose('Check each round with', 'AI decision');
	await expect.element(dialog.getByRole('textbox', { name: 'Decision criteria' })).toBeVisible();
	await expect.element(dialog.getByRole('textbox', { name: 'Value to check' })).not.toBeInTheDocument();
});

it('lets a repeated step keep its last result until a comparison matches', async () => {
	await openStep('fix', 'Fix');
	const redo = page.getByRole('switch', { name: 'Redo only when needed' });
	await redo.click();
	await expect.poll(async () => (await savedBlock()).then![0].redo_when).toBeDefined();
	await redo.click();
	await expect.poll(async () => (await savedBlock()).then![0].redo_when).toBeUndefined();
});

it('offers only steps that may run again inside a block', async () => {
	const dialog = await openStep('verify', 'Verify');
	await dialog.getByRole('button', { name: 'Add step', exact: true }).click();
	const picker = page.getByRole('complementary', { name: 'What happens next?' });
	await expect.element(picker.getByRole('button', { name: /^AI text/ })).toBeVisible();
	for (const name of [/^Create draft/, /^Repeat/, /^Wait/, /^AI Router/i])
		await expect.element(picker.getByRole('button', { name })).not.toBeInTheDocument();
});
