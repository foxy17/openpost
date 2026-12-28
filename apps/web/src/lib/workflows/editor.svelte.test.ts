import { afterEach, beforeEach, expect, it, vi, type MockInstance } from 'vitest';
import { commands, page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { QueryClientProvider } from '@tanstack/svelte-query';
import { client, type Workspace } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import { workspaceCtx } from '#lib/stores/workspace.svelte.ts';
import Editor from './editor.svelte';
import type { Workflow, Run } from './api';
import '../../routes/layout.css';

declare module 'vitest/browser' {
	interface BrowserCommands {
		dragPointer(selector: string, dx: number, dy: number): Promise<void>;
	}
}

const initial: Workflow = {
	id: 'sample-json',
	workspace_id: 'workspace-a',
	name: 'Sample JSON audit',
	description: '',
	enabled: false,
	revision: 1,
	published_revision: 0,
	created_at: '2026-10-02T00:00:00Z',
	updated_at: '2026-10-02T00:00:00Z',
	definition: {
		schema: 1,
		source: { kind: 'manual' },
		steps: [
			{
				id: 'parse',
				name: 'Parse sample',
				kind: 'parse_json',
				inputs: { text: { reference: 'source.body' } }
			}
		]
	}
};
const workspace: Workspace = {
	id: 'workspace-a',
	name: 'Audit',
	avatar_url: '',
	color: '#f97316',
	created_at: initial.created_at,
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
let run: Run;
let post: MockInstance<typeof client.POST>;

beforeEach(() => {
	queryClient.clear();
	localStorage.clear();
	workspaceCtx.currentWorkspace = workspace;
	run = {
		id: 'run',
		workspace_id: initial.workspace_id,
		workflow_id: initial.id,
		workflow_name: initial.name,
		workflow_revision: 1,
		revision: 1,
		created_at: initial.created_at,
		updated_at: initial.updated_at,
		definition: initial.definition,
		mode: 'preview',
		state: 'succeeded',
		source: {},
		steps: [],
		ai_calls: null
	};
	// SAFETY: This public transport fixture returns the declared run or workflow-run list; no other GET is used by these cases.
	vi.spyOn(client, 'GET').mockImplementation(
		async (path) =>
			({
				data: path === '/workflow-runs/{id}' ? run : [],
				response: new Response()
			}) as never
	);
	// SAFETY: Both tested POST operations return WorkflowRun; the complete fixture above satisfies that contract.
	post = vi
		.spyOn(client, 'POST')
		.mockResolvedValue({ data: run, response: new Response() } as never);
});

function renderEditor(workflow = initial) {
	return render(
		Editor,
		{ initial: workflow, accounts: [], connections: [] },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
}

async function openHistory(summary = run) {
	// SAFETY: Both history endpoints return typed Run fixtures. A stale summary may precede the detail.
	vi.mocked(client.GET).mockImplementation(
		async (path) =>
			({
				data: path === '/workflow-run-summaries' ? [summary] : run,
				response: new Response()
			}) as never
	);
	const screen = await renderEditor();
	await screen.getByRole('tab', { name: 'Runs', exact: true }).click();
	return screen;
}

async function openLayout(workflow = initial) {
	const screen = await renderEditor(workflow);
	screen.container.style.height = '850px';
	const node = screen.container.querySelector<HTMLElement>('.svelte-flow__node[data-id="parse"]')!;
	await expect.element(node).toBeVisible();
	await expect
		.poll(() => {
			const viewport = screen.container.querySelector<HTMLElement>('.svelte-flow__viewport')!;
			return new DOMMatrixReadOnly(viewport.style.transform).m42;
		})
		.not.toBe(0);
	return { screen, node };
}

function nodePosition(node: HTMLElement) {
	const transform = new DOMMatrixReadOnly(node.style.transform);
	return { x: transform.m41, y: transform.m42 };
}

async function focusCanvasNode(node: HTMLElement) {
	for (let count = 0; document.activeElement !== node && count < 40; count++) {
		await userEvent.keyboard('{Tab}');
	}
	expect(document.activeElement).toBe(node);
}

it('retains pointer placement locally on reopen without saving authored workflow content', async () => {
	await page.viewport(1280, 900);
	const put = vi.spyOn(client, 'PUT');
	const { screen, node } = await openLayout();
	const baseline = nodePosition(node);
	await commands.dragPointer('.svelte-flow__node[data-id="parse"]', 60, 50);
	await expect.poll(() => nodePosition(node)).not.toEqual(baseline);
	const moved = nodePosition(node);
	await screen.getByRole('button', { name: 'Undo', exact: true }).click();
	await expect.poll(() => nodePosition(node)).toEqual(baseline);
	await screen.getByRole('button', { name: 'Redo', exact: true }).click();
	await expect.poll(() => nodePosition(node)).toEqual(moved);
	await userEvent.keyboard('{Control>}s{/Control}');
	expect(put).not.toHaveBeenCalled();
	await screen.unmount();
	const reopened = await openLayout();
	await expect.poll(() => nodePosition(reopened.node)).toEqual(moved);
	await reopened.screen.getByRole('button', { name: 'Organize', exact: true }).click();
	const organizedNode = () =>
		reopened.screen.container.querySelector<HTMLElement>('.svelte-flow__node[data-id="parse"]')!;
	await expect.poll(() => nodePosition(organizedNode())).toEqual(baseline);
	await reopened.screen.getByRole('button', { name: 'Undo', exact: true }).click();
	await expect.poll(() => nodePosition(organizedNode())).toEqual(moved);
	await reopened.screen.getByRole('button', { name: 'Redo', exact: true }).click();
	await expect.poll(() => nodePosition(organizedNode())).toEqual(baseline);
	await reopened.screen.unmount();
	const organized = await openLayout();
	await expect.poll(() => nodePosition(organized.node)).toEqual(baseline);
	expect(put).not.toHaveBeenCalled();
});

it.each([390, 1280])(
	'records keyboard placement in local Undo history and retains it at %ipx',
	async (width) => {
		await page.viewport(width, 900);
		const put = vi.spyOn(client, 'PUT');
		const { screen, node } = await openLayout();
		const baseline = nodePosition(node);
		await focusCanvasNode(node);
		await userEvent.keyboard('{Enter}{ArrowRight}');
		await expect.poll(() => nodePosition(node)).toEqual({ x: baseline.x + 5, y: baseline.y });
		await userEvent.keyboard('{ArrowDown}');
		const moved = { x: baseline.x + 5, y: baseline.y + 5 };
		await expect.poll(() => nodePosition(node)).toEqual(moved);
		if (width === 1280)
			await expect.element(screen.getByRole('button', { name: 'Undo', exact: true })).toBeEnabled();
		await userEvent.keyboard('{Control>}z{/Control}');
		await expect.poll(() => nodePosition(node)).toEqual({ x: baseline.x + 5, y: baseline.y });
		await userEvent.keyboard('{Control>}{Shift>}z{/Shift}{/Control}');
		await expect.poll(() => nodePosition(node)).toEqual(moved);
		await userEvent.keyboard('{Tab}{ArrowLeft}');
		await expect.poll(() => nodePosition(node)).toEqual({ x: baseline.x, y: baseline.y + 5 });
		await userEvent.keyboard('{Control>}z{/Control}');
		await expect.poll(() => nodePosition(node)).toEqual(moved);
		await screen.unmount();
		const reopened = await openLayout();
		await expect.poll(() => nodePosition(reopened.node)).toEqual(moved);
		await expect
			.element(reopened.screen.getByText('Saved in this browser', { exact: true }))
			.toBeVisible();
		expect(put).not.toHaveBeenCalled();
	}
);

it('keeps positions scoped to the owning workflow and workspace', async () => {
	await page.viewport(1280, 900);
	const { screen, node } = await openLayout();
	const baseline = nodePosition(node);
	await focusCanvasNode(node);
	await userEvent.keyboard('{Enter}{ArrowRight}');
	const moved = { x: baseline.x + 5, y: baseline.y };
	await expect.poll(() => nodePosition(node)).toEqual(moved);
	await screen.unmount();
	const other = await openLayout({ ...initial, id: 'other-workflow' });
	await expect.poll(() => nodePosition(other.node)).toEqual(baseline);
	await other.screen.unmount();
	workspaceCtx.currentWorkspace = { ...workspace, id: 'workspace-b' };
	const otherWorkspace = await openLayout({
		...initial,
		workspace_id: 'workspace-b'
	});
	await expect.poll(() => nodePosition(otherWorkspace.node)).toEqual(baseline);
	await otherWorkspace.screen.unmount();
	workspaceCtx.currentWorkspace = workspace;
	const original = await openLayout();
	await expect.poll(() => nodePosition(original.node)).toEqual(moved);
});
afterEach(() => {
	queryClient.clear();
	workspaceCtx.currentWorkspace = null;
	vi.restoreAllMocks();
});

async function openSample(workflow = initial) {
	const screen = await renderEditor(workflow);
	await screen.getByRole('button', { name: 'Test data', exact: true }).click();
	return page.getByRole('dialog', { name: 'Run manually', exact: true });
}

it.each([{ width: 320, scheme: 'dark' }])(
	'reports malformed sample JSON before node variables at $width in $scheme and recovers',
	async ({ width, scheme }) => {
		await page.viewport(width, 900);
		document.documentElement.classList.toggle('dark', scheme === 'dark');
		const dialog = await openSample();
		const { left, right } = dialog.element().getBoundingClientRect();
		expect(left).toBeGreaterThanOrEqual(0);
		expect(right).toBeLessThanOrEqual(width);
		const sample = dialog.getByRole('textbox', { name: 'Sample input (JSON)' });
		await sample.fill('{bad');
		await dialog.getByRole('button', { name: 'Run preview', exact: true }).last().click();
		await expect.element(page.getByRole('alert')).toHaveTextContent('Enter valid JSON.');
		await expect.element(sample).toHaveValue('{bad');
		await expect.element(sample).toHaveFocus();
		await expect.element(sample).toHaveAttribute('aria-invalid', 'true');
		await expect.element(sample).toHaveAttribute('aria-describedby', 'workflow-inspector-error');
		expect(post).not.toHaveBeenCalled();
		const value = {
			body: '{"ok":true}',
			count: 7,
			enabled: false,
			nullable: null,
			values: ['é', 2]
		};
		await sample.fill(JSON.stringify(value));
		await dialog.getByRole('button', { name: 'Run preview', exact: true }).last().click();
		expect(post).toHaveBeenCalledExactlyOnceWith('/workflows/{id}/runs', {
			params: {
				query: { workspace_id: initial.workspace_id },
				path: { id: initial.id }
			},
			body: { expected_revision: 1, mode: 'preview', source: value }
		});
	}
);

/** Settings, input and output next to each other need the large view. */
async function enlarge() {
	await page.getByRole('button', { name: 'Open large view', exact: true }).click();
	await expect
		.element(page.getByRole('button', { name: 'Dock beside canvas', exact: true }))
		.toBeVisible();
}
/** The runs in the list beside the canvas. */
const listed = (name: RegExp) => page.getByRole('listitem').getByRole('button', { name });

/** From the trigger's test data to the first step, inside the workspace. */
async function moveToParse() {
	await page.getByRole('button', { name: 'Next step: Parse sample', exact: true }).click();
	await expect
		.element(page.getByRole('dialog', { name: 'Parse sample', exact: true }))
		.toBeVisible();
}
const testStep = () => page.getByRole('button', { name: 'Test this step', exact: true });

it('takes a rejected node test back to its sample data without substituting an empty source', async () => {
	await page.viewport(1280, 900);
	const dialog = await openSample();
	const sample = dialog.getByRole('textbox', { name: 'Sample input (JSON)' });
	await sample.fill('{bad');
	await moveToParse();
	await testStep().click();
	expect(post).not.toHaveBeenCalled();
	await expect.element(page.getByRole('alert')).toHaveTextContent('Enter valid JSON.');
	const reopened = page.getByRole('textbox', { name: 'Sample input (JSON)' });
	await expect.element(reopened).toHaveFocus();
	const value = { body: '{"ok":true}', missing: null };
	await reopened.fill(JSON.stringify(value));
	await moveToParse();
	await testStep().click();
	expect(post).toHaveBeenCalledExactlyOnceWith('/workflows/{id}/test-node', {
		params: {
			query: { workspace_id: initial.workspace_id },
			path: { id: initial.id }
		},
		body: { expected_revision: 1, step_id: 'parse', data: { source: value } }
	});
});

it.each([{ value: 7 }, { value: null }, { value: [true, 'é', { value: null }] }])(
	'preserves valid node-test JSON $value while previews require an object',
	async ({ value }) => {
		await page.viewport(1280, 900);
		const workflow: Workflow = {
			...initial,
			definition: {
				...initial.definition,
				steps: [
					{
						id: 'parse',
						name: 'Parse sample',
						kind: 'parse_json',
						inputs: { text: { literal: '{"ok":true}' } }
					}
				]
			}
		};
		run.definition = workflow.definition;
		run.mode = 'test';
		const dialog = await openSample(workflow);
		const sample = dialog.getByRole('textbox', { name: 'Sample input (JSON)' });
		await sample.fill(JSON.stringify(value));
		await dialog.getByRole('button', { name: 'Run preview', exact: true }).click();
		await expect
			.element(page.getByRole('alert'))
			.toHaveTextContent('Sample data must be a JSON object.');
		await expect.element(sample).toHaveFocus();
		await expect.element(sample).toHaveAttribute('aria-invalid', 'true');
		expect(post).not.toHaveBeenCalled();
		await moveToParse();
		await testStep().click();
		expect(post).toHaveBeenCalledExactlyOnceWith('/workflows/{id}/test-node', {
			params: {
				query: { workspace_id: initial.workspace_id },
				path: { id: initial.id }
			},
			body: { expected_revision: 1, step_id: 'parse', data: { source: value } }
		});
	}
);

it.each([390, 1280])(
	'opens the newest run and updates its card from the newer detail at %ipx',
	async (width) => {
		await page.viewport(width, 900);
		const queued: Run = { ...run, mode: 'test', state: 'queued', revision: 1 };
		run = { ...queued, state: 'succeeded', revision: 2 };
		const screen = await openHistory(queued);
		// The run opens on its canvas. Its summary leads to the rest.
		await screen.getByRole('button', { name: /^Completed/, expanded: false }).click();
		await expect.element(page.getByText('Workflow revision 1 · Test this step')).toBeVisible();
		if (width === 1280) {
			await expect.element(listed(/^Completed/)).toBeVisible();
			await expect.element(listed(/^Queued/)).not.toBeInTheDocument();
		}
		expect(post).not.toHaveBeenCalled();
	}
);

it('explains retained child states under a cancelled run', async () => {
	await page.viewport(320, 900);
	run = {
		...run,
		mode: 'live',
		state: 'cancelled',
		revision: 4,
		current_step_id: 'wait',
		source: { body: '{"ok":true}' },
		definition: {
			...initial.definition,
			steps: [
				...(initial.definition.steps ?? []),
				{
					id: 'wait',
					name: 'Wait',
					kind: 'wait',
					inputs: { minutes: { literal: 1 } }
				}
			]
		},
		steps: [
			{
				step_id: 'parse',
				kind: 'parse_json',
				name: 'Parse sample',
				state: 'succeeded',
				started_at: '2026-10-02T00:00:00Z',
				completed_at: '2026-10-02T00:00:01Z',
				inputs: { text: '{"ok":true}' },
				output: { value: { ok: true } }
			},
			{
				step_id: 'wait',
				kind: 'wait',
				name: 'Wait',
				state: 'waiting',
				started_at: '2026-10-02T00:00:01Z',
				inputs: { minutes: 1 },
				output: { until: '2026-10-02T00:01:00Z' }
			}
		]
	};
	const screen = await openHistory();
	const card = (id: string) => screen.container.querySelector(`[data-id="${id}"] button`);
	await expect.poll(() => card('parse')?.textContent).toMatch(/Completed/);
	expect(card('wait')?.textContent).toMatch(/Waiting/);
	await screen.getByRole('button', { name: /^Cancelled/, expanded: false }).click();
	await expect
		.element(
			screen.getByRole('button', {
				name: 'Cancel remaining steps',
				exact: true
			})
		)
		.not.toBeInTheDocument();
	expect(post).not.toHaveBeenCalled();
});

it.each(['test', 'preview'] as const)(
	'marks historical %s output after a draft input edit without changing its result',
	async (mode) => {
		await page.viewport(1280, 900);
		const workflow: Workflow = {
			...initial,
			definition: {
				...initial.definition,
				steps: [
					{
						id: 'parse',
						name: 'Parse sample',
						kind: 'parse_json',
						inputs: { text: { literal: '{"value":1}' } }
					},
					{
						id: 'other',
						name: 'Other',
						kind: 'parse_json',
						inputs: { text: { literal: '{}' } }
					}
				]
			}
		};
		run = {
			...run,
			mode,
			definition:
				mode === 'test'
					? {
							schema: 1,
							source: { kind: 'manual' },
							steps: [workflow.definition.steps![0]]
						}
					: workflow.definition,
			steps: [
				{
					step_id: 'parse',
					kind: 'parse_json',
					name: 'Parse sample',
					state: 'succeeded',
					started_at: initial.created_at,
					inputs: { text: '{"value":1}' },
					output: { data: { value: 1 } }
				}
			]
		};
		// SAFETY: This save fixture returns the declared complete Workflow after the one independently authored literal change.
		vi.spyOn(client, 'PUT').mockResolvedValue({
			data: { ...workflow, revision: 2 },
			response: new Response()
		} as never);
		// SAFETY: This complete immutable Run is the declared response of the public execution fixture.
		post.mockResolvedValue({ data: run, response: new Response() } as never);
		const originalRun = structuredClone(run);
		const screen = await renderEditor(workflow);
		screen.container.style.height = '850px';
		await screen.getByRole('button', { name: /^Parse sample / }).click();
		await enlarge();
		if (mode === 'test') await testStep().click();
		else {
			await page.getByRole('button', { name: 'Back to canvas', exact: true }).click();
			await screen.getByRole('button', { name: 'Run preview', exact: true }).click();
			await screen.getByRole('tab', { name: 'Editor', exact: true }).click();
			await screen.getByRole('button', { name: /^Parse sample / }).click();
		}
		const output = page.getByRole('region', { name: 'Output', exact: true });
		await output.getByRole('tab', { name: 'JSON', exact: true }).click();
		expect(JSON.parse(output.element().querySelector('pre')!.textContent!)).toEqual({
			data: { value: 1 }
		});
		expect(
			page
				.getByText(
					'Configuration or test data changed since this result. Run again to check the current draft.',
					{ exact: true }
				)
				.query()
		).toBeNull();
		await page.getByRole('textbox', { name: 'Text', exact: true }).fill('{"value":2}');
		await expect
			.element(
				output.getByText(
					'Configuration or test data changed since this result. Run again to check the current draft.',
					{ exact: true }
				)
			)
			.toBeVisible();
		await expect.element(output.getByText('Completed', { exact: true })).toBeVisible();
		expect(JSON.parse(output.element().querySelector('pre')!.textContent!)).toEqual({
			data: { value: 1 }
		});
		expect(run).toEqual(originalRun);
	}
);

it('names a run that was not live in the list', async () => {
	await page.viewport(1280, 900);
	run = { ...run, mode: 'test', workflow_revision: 7 };
	const screen = await openHistory();
	await expect.element(listed(/^Completed.*Test this step/)).toBeVisible();
	await screen.getByRole('button', { name: /^Completed/, expanded: false }).click();
	await expect.element(screen.getByText('Workflow revision 7 · Test this step')).toBeVisible();
});

it('edits named routes on a phone while keeping the canvas left to right', async () => {
	await page.viewport(320, 800);
	const original = document.documentElement.dir;
	document.documentElement.dir = 'rtl';
	try {
		const screen = await renderEditor({
			...initial,
			definition: {
				schema: 1,
				source: { kind: 'manual' },
				steps: [
					{
						id: 'router',
						name: 'Sort comments',
						kind: 'ai_router',
						inputs: { text: { reference: 'source.body' } },
						routes: [
							{ id: 'a', label: 'Sales', description: 'Price' },
							{ id: 'b', label: 'Other', description: 'Other' }
						],
						fallback: 'skip'
					}
				]
			}
		});
		screen.container.style.height = '780px';
		expect(screen.container.querySelector('.workflow-canvas')?.getAttribute('dir')).toBe('ltr');
		await expect.element(screen.getByRole('button', { name: 'Add to Sales' })).toBeInTheDocument();
		await screen.getByText('Sort comments', { exact: true }).click();
		page.getByRole('button', { name: 'Add route', exact: true }).element().scrollIntoView();
		await page.screenshot({ path: '__screenshots__/router610-phone.png' });
		await page.getByRole('button', { name: 'Add route', exact: true }).click();
		const input = page.getByRole('textbox', { name: 'Route 3', exact: true });
		await input.fill('Help');
		await page.getByRole('button', { name: 'Move route 3 up' }).click();
		await expect
			.element(page.getByRole('textbox', { name: 'Route 2', exact: true }))
			.toHaveValue('Help');
		expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(320);
		await page.viewport(390, 844);
		document.documentElement.classList.add('dark');
		await page.screenshot({ path: '__screenshots__/router610-dark.png' });
		document.documentElement.classList.remove('dark');
		await page.getByRole('button', { name: 'Remove route 2' }).click();
		await expect
			.element(page.getByRole('textbox', { name: 'Route 2', exact: true }))
			.toHaveValue('Other');
	} finally {
		document.documentElement.dir = original;
	}
});

it('explains skipped routes from the immutable history snapshot', async () => {
	await page.viewport(1280, 900);
	run = {
		...run,
		mode: 'live',
		definition: {
			schema: 1,
			source: { kind: 'manual' },
			steps: [
				{
					id: 'router',
					name: 'Sort comments',
					kind: 'ai_router',
					inputs: {},
					fallback: 'skip',
					routes: [
						{ id: 'help', label: 'Customer support', description: 'Questions' },
						{ id: 'other', label: 'Other', description: 'Other' }
					]
				}
			]
		},
		steps: [
			{
				step_id: 'router',
				kind: 'ai_router',
				name: 'Sort comments',
				state: 'succeeded',
				started_at: initial.created_at,
				inputs: {},
				output: {
					matched: false,
					route: 'help',
					probability: 0.54,
					margin: 0.08,
					status: 'skipped',
					uncertainty_reason: 'low_margin'
				}
			}
		]
	};
	const screen = await openHistory();
	await expect.poll(() => stepButton('router')).toBeTruthy();
	await userEvent.click(stepButton('router'));
	for (const text of ['Customer support', '54%', '8%', 'Too close to the next route', 'Skipped'])
		await expect.element(screen.getByText(text, { exact: true }).first()).toBeVisible();
});

const twoSteps: Workflow = {
	...initial,
	definition: {
		schema: 1,
		source: { kind: 'manual' },
		steps: [
			{
				id: 'parse',
				name: 'Parse sample',
				kind: 'parse_json',
				inputs: { text: { literal: '{"value":1}' } }
			},
			{ id: 'pause', name: 'Cool off', kind: 'wait', inputs: { minutes: { literal: 5 } } }
		]
	}
};
const stepButton = (id: string) =>
	document.querySelector<HTMLElement>(`.svelte-flow__node[data-id="${id}"] button`)!;
const workspaceFor = (name: string) => page.getByRole('dialog', { name, exact: true });
const postText = () => page.getByRole('textbox', { name: 'Text', exact: true });
const value = (reference: string) =>
	document.querySelector<HTMLElement>(`[data-variable="${reference}"]`)!;

it('opens a step over the canvas and gives the keyboard back to its node', async () => {
	await page.viewport(1280, 900);
	await openLayout(twoSteps);
	await userEvent.click(stepButton('pause'));
	const dialog = workspaceFor('Cool off');
	await expect.element(dialog.getByRole('button', { name: 'Input', exact: true })).toBeVisible();
	await enlarge();
	await expect.element(dialog.getByRole('region', { name: 'Input', exact: true })).toBeVisible();
	await expect.element(dialog.getByRole('region', { name: 'Output', exact: true })).toBeVisible();
	// Typing in a field is never a canvas shortcut.
	const name = page.getByRole('textbox', { name: 'Step name', exact: true });
	await name.fill('Rest');
	await userEvent.keyboard('{Backspace}{Delete}');
	await expect.element(name).toHaveValue('Res');
	await userEvent.keyboard('{Escape}');
	await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();
	expect(document.activeElement).toBe(stepButton('pause'));
	await userEvent.keyboard('{Delete}');
	await expect.poll(() => stepButton('pause')).toBeNull();
	stepButton('parse').focus();
	await userEvent.keyboard('{Enter}');
	await expect.element(workspaceFor('Parse sample')).toBeVisible();
});

it('moves between steps with the strip and Alt with the arrow keys', async () => {
	await page.viewport(1280, 900);
	await openLayout(twoSteps);
	stepButton('parse').focus();
	await userEvent.keyboard('{Enter}');
	await expect.element(workspaceFor('Parse sample')).toBeVisible();
	await userEvent.keyboard('{Alt>}{ArrowRight}{/Alt}');
	await expect.element(workspaceFor('Cool off')).toBeVisible();
	await userEvent.keyboard('{Alt>}{ArrowLeft}{ArrowLeft}{/Alt}');
	await expect.element(workspaceFor('Run manually')).toBeVisible();
	await page.getByRole('button', { name: 'Next step: Parse sample', exact: true }).click();
	await expect.element(workspaceFor('Parse sample')).toBeVisible();
	await userEvent.keyboard('{Escape}');
	await expect.poll(() => document.activeElement).toBe(stepButton('parse'));
});

it('adds a value to the field used last, by press, by key and at the place it is dropped', async () => {
	await page.viewport(1280, 900);
	await openLayout({
		...initial,
		definition: {
			...initial.definition,
			steps: [
				{
					id: 'parse',
					name: 'Parse sample',
					kind: 'parse_json',
					inputs: { text: { literal: 'Read this' } }
				}
			]
		}
	});
	await userEvent.click(stepButton('parse'));
	await enlarge();
	await expect.element(postText()).toHaveTextContent('Read this');
	value('source.title').focus();
	await userEvent.keyboard('{Enter}');
	await expect.element(postText()).toHaveTextContent('Read this Source: title');
	await expect.element(postText()).toHaveFocus();
	await userEvent.keyboard('!');
	await userEvent.click(value('source.url'));
	await expect.element(postText()).toHaveTextContent('Read this Source: title!Source: url');
	const transfer = new DataTransfer();
	const line = postText().element().querySelector('.cm-line')!.getBoundingClientRect();
	const at = { clientX: line.left + 1, clientY: line.top + line.height / 2 };
	const drag = (type: string, target: Element) =>
		target.dispatchEvent(
			new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: transfer, ...at })
		);
	drag('dragstart', value('source.body'));
	await expect.poll(() => document.querySelectorAll('[data-takes-variable]').length).toBe(1);
	drag('dragover', postText().element());
	drag('drop', postText().element());
	drag('dragend', value('source.body'));
	await expect
		.element(postText())
		.toHaveTextContent('Source: bodyRead this Source: title!Source: url');
	await expect.poll(() => document.querySelectorAll('[data-takes-variable]').length).toBe(0);
});

it('lets Escape close the variable suggestions before the workspace', async () => {
	await page.viewport(1280, 900);
	await openLayout(twoSteps);
	await userEvent.click(stepButton('parse'));
	await userEvent.click(postText());
	await userEvent.keyboard('{{{{ti');
	const suggestions = page.getByRole('listbox');
	await expect.element(suggestions).toBeVisible();
	await userEvent.keyboard('{Escape}');
	await expect.element(suggestions).not.toBeInTheDocument();
	await expect.element(workspaceFor('Parse sample')).toBeVisible();
	await userEvent.keyboard('{Escape}');
	await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();
});

it('keeps what each step gave and feeds it to the next one', async () => {
	await page.viewport(1280, 900);
	const workflow: Workflow = {
		...initial,
		definition: {
			...initial.definition,
			steps: [
				{
					id: 'parse',
					name: 'Parse sample',
					kind: 'parse_json',
					inputs: { text: { literal: '{"piece":"Bowl"}' } }
				},
				{
					id: 'shape',
					name: 'Shape it',
					kind: 'code',
					inputs: { data: { reference: 'parse.data' }, code: { literal: 'return input;' } }
				}
			]
		}
	};
	run = {
		...run,
		mode: 'test',
		steps: [
			{
				step_id: 'parse',
				kind: 'parse_json',
				name: 'Parse sample',
				state: 'succeeded',
				started_at: '2026-10-02T00:00:00.000Z',
				completed_at: '2026-10-02T00:00:00.240Z',
				inputs: {},
				output: { data: { piece: 'Bowl' } }
			}
		]
	};
	// SAFETY: This complete Run is the declared response of the node-test endpoint.
	post.mockResolvedValue({ data: run, response: new Response() } as never);
	await openLayout(workflow);
	await userEvent.click(stepButton('shape'));
	await expect.element(workspaceFor('Shape it')).toBeVisible();
	await enlarge();
	await userEvent.keyboard('{Control>}{Enter}{/Control}');
	// Its input is still unknown, so the test says which step comes first.
	expect(post).not.toHaveBeenCalled();
	await page.getByRole('button', { name: 'Open Parse sample', exact: true }).click();
	await expect.element(workspaceFor('Parse sample')).toBeVisible();
	await userEvent.keyboard('{Control>}{Enter}{/Control}');
	const output = page.getByRole('region', { name: 'Output', exact: true });
	await expect.element(output.getByText('Bowl', { exact: true })).toBeVisible();
	await expect.element(output.getByText(/240 ms/)).toBeVisible();
	await userEvent.keyboard('{Alt>}{ArrowRight}{/Alt}');
	const input = page.getByRole('region', { name: 'Input', exact: true });
	await expect.element(input.getByText('Bowl', { exact: true })).toBeVisible();
	run = {
		...run,
		id: 'second',
		steps: [
			{ ...run.steps![0], step_id: 'shape', kind: 'code', state: 'failed', error: 'no glaze' }
		]
	};
	// SAFETY: As above, for the second step's own test run.
	post.mockResolvedValue({ data: run, response: new Response() } as never);
	await testStep().click();
	await expect.element(output.getByRole('alert')).toHaveTextContent('No glaze.');
	expect(post.mock.lastCall).toMatchObject([
		'/workflows/{id}/test-node',
		{ body: { step_id: 'shape', data: { parse: { data: { piece: 'Bowl' } } } } }
	]);
	await userEvent.click(page.getByRole('button', { name: 'Previous step: Parse sample' }));
	await expect.element(output.getByText('Bowl', { exact: true })).toBeVisible();
});

it('opens a step with what it received and gave in the last run', async () => {
	await page.viewport(1280, 900);
	run = {
		...run,
		mode: 'live',
		source: { id: '7', title: 'Kiln news', body: '{"piece":"Vase"}', url: '', published_at: '' },
		steps: [
			{
				step_id: 'parse',
				kind: 'parse_json',
				name: 'Parse sample',
				state: 'succeeded',
				started_at: '2026-10-02T00:00:00.000Z',
				completed_at: '2026-10-02T00:00:00.240Z',
				inputs: {},
				output: { data: { piece: 'Vase' } }
			}
		]
	};
	// SAFETY: The summary list and the run detail both accept this complete Run fixture.
	vi.mocked(client.GET).mockImplementation(
		async (path) =>
			({
				data: path === '/workflow-run-summaries' ? [run] : run,
				response: new Response()
			}) as never
	);
	await openLayout();
	await userEvent.click(stepButton('parse'));
	await expect.element(workspaceFor('Parse sample')).toBeVisible();
	await enlarge();
	await expect
		.element(page.getByRole('region', { name: 'Input', exact: true }).getByText('Kiln news'))
		.toBeVisible();
	await expect
		.element(page.getByRole('region', { name: 'Output', exact: true }).getByText('Vase'))
		.toBeVisible();
});

it('remembers the pane widths, and shows one pane at a time on a phone', async () => {
	await page.viewport(1280, 900);
	const { screen } = await openLayout(twoSteps);
	await userEvent.click(stepButton('parse'));
	await enlarge();
	const handle = page.getByRole('separator', { name: 'Resize input', exact: true });
	const before = Number(handle.element().getAttribute('aria-valuenow'));
	handle.element().focus();
	await userEvent.keyboard('{ArrowRight}{ArrowRight}');
	const widened = Number(handle.element().getAttribute('aria-valuenow'));
	expect(widened).toBe(before + 32);
	await screen.unmount();
	await openLayout(twoSteps);
	await userEvent.click(stepButton('parse'));
	await enlarge();
	await expect.element(handle).toHaveAttribute('aria-valuenow', String(widened));
	await page.viewport(390, 780);
	await expect.element(postText()).toBeVisible();
	const input = page.getByRole('region', { name: 'Input', exact: true });
	await expect.element(input).not.toBeInTheDocument();
	await page.getByRole('button', { name: 'Input', exact: true }).click();
	await expect.element(input).toBeVisible();
	// A pressed value shows the setting it went into.
	await userEvent.click(value('source.title'));
	await expect.element(postText()).toHaveFocus();
	await expect.element(input).not.toBeInTheDocument();
});

it('tests the step it was asked to, whatever is opened while saving', async () => {
	await page.viewport(1280, 900);
	const put = Promise.withResolvers<void>();
	const workflow = structuredClone(twoSteps);
	workflow.definition.steps!.push({
		id: 'other',
		name: 'Other',
		kind: 'parse_json',
		inputs: { text: { literal: '{}' } }
	});
	vi.spyOn(client, 'PUT').mockImplementation(async () => {
		await put.promise;
		// SAFETY: The save answers with the complete declared Workflow.
		return { data: { ...workflow, revision: 2 }, response: new Response() } as never;
	});
	await openLayout(workflow);
	await userEvent.click(stepButton('parse'));
	await postText().fill('{"value":2}');
	await testStep().click();
	await userEvent.click(stepButton('other'));
	put.resolve();
	await expect.poll(() => post.mock.calls.length).toBe(1);
	expect(post.mock.lastCall).toMatchObject([
		'/workflows/{id}/test-node',
		{ body: { step_id: 'parse' } }
	]);
	await expect.element(postText()).toBeVisible();
});

it('stays on the chosen run while a step test is on its way', async () => {
	await page.viewport(1280, 900);
	const older: Run = { ...run, id: 'older', state: 'cancelled' };
	const answer = Promise.withResolvers<void>();
	await openLayout(twoSteps);
	// SAFETY: Both history endpoints return typed Run fixtures.
	vi.mocked(client.GET).mockImplementation(
		async (path) =>
			({
				data: path === '/workflow-run-summaries' ? [run, older] : older,
				response: new Response()
			}) as never
	);
	post.mockImplementation(async () => {
		await answer.promise;
		// SAFETY: The test answers with the complete declared Run.
		return { data: { ...run, id: 'tested', mode: 'test' }, response: new Response() } as never;
	});
	await userEvent.click(stepButton('parse'));
	await testStep().click();
	await page.getByRole('tab', { name: 'Runs', exact: true }).click();
	await listed(/^Cancelled/).click();
	answer.resolve();
	await expect.poll(() => post.mock.calls.length).toBe(1);
	await expect.element(listed(/^Cancelled/)).toHaveAttribute('aria-pressed', 'true');
});

it('never changes the draft from a run', async () => {
	await page.viewport(1280, 900);
	await openLayout(twoSteps);
	await userEvent.click(stepButton('pause'));
	await page.getByRole('textbox', { name: 'Step name', exact: true }).fill('Rest');
	await userEvent.keyboard('{Escape}');
	const undo = page.getByRole('button', { name: 'Undo', exact: true });
	await expect.element(undo).toBeEnabled();
	await page.getByRole('tab', { name: 'Runs', exact: true }).click();
	await expect.element(undo).toBeDisabled();
	await page.getByRole('tab', { name: 'Editor', exact: true }).click();
	await expect.element(undo).toBeEnabled();
});

it('offers another try when a run cannot be loaded', async () => {
	await page.viewport(1280, 900);
	let fail = true;
	const screen = await renderEditor();
	vi.mocked(client.GET).mockImplementation(async (path) => {
		const listing = path === '/workflow-run-summaries';
		// SAFETY: The list holds a complete Run fixture; the detail fails once and then answers with it.
		return (
			fail && !listing
				? { error: { detail: 'No run today' }, response: new Response(null, { status: 404 }) }
				: { data: listing ? [run] : run, response: new Response() }
		) as never;
	});
	await screen.getByRole('tab', { name: 'Runs', exact: true }).click();
	const again = screen.getByRole('button', { name: 'Try again', exact: true });
	await expect.element(again).toBeVisible();
	fail = false;
	await again.click();
	await expect.poll(() => stepButton('parse')).toBeTruthy();
});
