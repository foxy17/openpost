import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { QueryClientProvider } from '@tanstack/svelte-query';
import type { PythonStatus } from '@openpost/query-catalog';
import { client, type Workspace } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import { workspaceCtx } from '#lib/stores/workspace.svelte.ts';
import { newStep } from './catalog';
import Editor from './editor.svelte';
import NodePicker from './node-picker.svelte';
import type { Save, Workflow } from './api';
import '../../routes/layout.css';

const python: PythonStatus = {
	available: true,
	python: '3.12.16',
	packages: [
		{ name: 'ytscrape', version: '2.2.0', active: true, needs: [], created_at: '' },
		{ name: 'ytscrape', version: '2.1.0', active: false, needs: [], created_at: '' }
	]
};

beforeEach(async () => {
	queryClient.clear();
	localStorage.clear();
	// SAFETY: The editor reads only the workspace identity and role here.
	workspaceCtx.currentWorkspace = { id: 'workspace-a', name: 'Studio', role: 'admin' } as Workspace;
	await page.viewport(1440, 900);
	vi.spyOn(client, 'GET').mockImplementation(async (path: string) => {
		const data = path === '/workflow-python' ? python : [];
		// SAFETY: Every other endpoint read here accepts an empty list.
		return { data, response: new Response() } as never;
	});
});
afterEach(() => {
	workspaceCtx.currentWorkspace = null;
	vi.restoreAllMocks();
});

it('lets a step import an installed package and clear a removed one', async () => {
	const step = { ...newStep('python'), id: 'script' };
	step.inputs = { ...step.inputs, packages: { literal: ['gone'] } };
	const initial: Workflow = {
		id: 'shorts',
		workspace_id: 'workspace-a',
		name: 'Shorts',
		description: '',
		enabled: false,
		revision: 1,
		published_revision: 0,
		created_at: '2026-12-28T00:00:00Z',
		updated_at: '2026-12-28T00:00:00Z',
		definition: { schema: 1, source: { kind: 'manual' }, steps: [step] }
	};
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
			'.svelte-flow__node[data-id="script"] button[aria-pressed]'
		);
	await expect.poll(card).not.toBeNull();
	card()!.click();
	await expect.element(page.getByText('The Python package gone is not installed.')).toBeVisible();
	await page.getByRole('checkbox', { name: 'ytscrape 2.2.0' }).click();
	await page.getByRole('checkbox', { name: 'gone Not installed' }).click();
	const packages = () => saved?.definition.steps![0].inputs!.packages.literal;
	await expect.poll(packages, { timeout: 5000 }).toEqual(['ytscrape']);
	await expect.element(page.getByRole('checkbox', { name: /^gone/ })).not.toBeInTheDocument();
});

it('is offered only where Python is set up', async () => {
	const props = {
		sourceKind: 'manual' as const,
		onrecipe: vi.fn(),
		onadd: vi.fn(),
		onsource: vi.fn(),
		onclose: vi.fn()
	};
	const view = await render(NodePicker, props);
	await expect.element(page.getByRole('button', { name: /^JavaScript/ })).toBeVisible();
	await expect.element(page.getByRole('button', { name: /^Python/ })).not.toBeInTheDocument();
	await view.rerender({ python: true });
	await page.getByRole('button', { name: /^Python/ }).click();
	expect(props.onadd).toHaveBeenCalledWith('python');
});
