import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { QueryClientProvider } from '@tanstack/svelte-query';
import { client, type Workspace } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import { workspaceCtx } from '#lib/stores/workspace.svelte.ts';
import Editor from './editor.svelte';
import type { Save, Workflow } from './api';
import '../../routes/layout.css';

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
			{
				id: 'save',
				name: 'Create draft',
				kind: 'create_draft',
				inputs: { text: { literal: 'The script' }, account_ids: { literal: ['account'] } }
			}
		]
	}
};

beforeEach(async () => {
	queryClient.clear();
	localStorage.clear();
	// SAFETY: The editor reads only the workspace identity and role here.
	workspaceCtx.currentWorkspace = { id: 'workspace-a', name: 'Studio', role: 'admin' } as Workspace;
	await page.viewport(1440, 900);
	// SAFETY: Only list endpoints are read here, and each accepts an empty list.
	vi.spyOn(client, 'GET').mockResolvedValue({ data: [], response: new Response() } as never);
});
afterEach(() => {
	workspaceCtx.currentWorkspace = null;
	vi.restoreAllMocks();
});

it('saves a draft step to Ideas and back without losing its accounts', async () => {
	let saved: Save | undefined;
	vi.spyOn(client, 'PUT').mockImplementation(async (_path, options) => {
		// SAFETY: The editor only sends workflow saves through PUT.
		saved = (options as { body: Save }).body;
		// SAFETY: Saving answers with the workflow that was sent, one revision later.
		return { data: { ...initial, ...saved, revision: 2 }, response: new Response() } as never;
	});
	await render(
		Editor,
		{ initial, accounts: [], connections: [] },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
	const card = () =>
		document.querySelector<HTMLButtonElement>(
			'.svelte-flow__node[data-id="save"] button[aria-pressed]'
		);
	await expect.poll(card).not.toBeNull();
	card()!.click();
	await page.getByLabelText('Save to', { exact: true }).click();
	await page.getByRole('option', { name: 'Ideas', exact: true }).click();
	await expect.element(page.getByLabelText('Type', { exact: true })).toHaveTextContent('Video');
	await expect.poll(() => saved, { timeout: 5000 }).toBeDefined();
	expect(saved!.definition.steps![0]).toMatchObject({
		kind: 'save_idea',
		name: 'Save idea',
		inputs: { text: { literal: 'The script' }, type: { literal: 'video' } }
	});

	await page.getByLabelText('Save to', { exact: true }).click();
	await page.getByRole('option', { name: 'Posts', exact: true }).click();
	await expect
		.poll(() => saved!.definition.steps![0], { timeout: 5000 })
		.toMatchObject({
			kind: 'create_draft',
			inputs: { text: { literal: 'The script' }, account_ids: { literal: ['account'] } }
		});
});
