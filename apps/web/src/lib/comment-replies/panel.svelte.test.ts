import { QueryClientProvider } from '@tanstack/svelte-query';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { cleanup, render } from 'vitest-browser-svelte';
import { page } from 'vitest/browser';
import { client } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import Panel from './panel.svelte';
import '../../routes/layout.css';

const get = vi.spyOn(client, 'GET');
const put = vi.spyOn(client, 'PUT');
const post = vi.spyOn(client, 'POST');
const defaults = {
	context: 'Be playful.',
	model: '',
	delivery: 'review',
	daily_limit: 50,
	new_posts: false,
	available: true,
	server_model: 'house-model'
};
const settings = {
	enabled: false,
	context: '',
	context_mode: 'add',
	model: '',
	delivery: 'default',
	defaults
};
let written = 'It was the conductor.';

beforeEach(() => {
	written = 'It was the conductor.';
	// SAFETY: These are the answers of the endpoints the panel uses.
	get.mockImplementation((async (path: string) => ({
		data: path.endsWith('/models')
			? { models: ['quick-model'] }
			: path.startsWith('/workflow-runs')
				? { id: 'run', state: 'succeeded', revision: 1, steps: [{ output: { text: written } }] }
				: settings,
		response: new Response()
	})) as never);
	// SAFETY: As above.
	put.mockResolvedValue({ data: settings, response: new Response() } as never);
	// SAFETY: As above.
	post.mockResolvedValue({ data: { id: 'run' }, response: new Response() } as never);
});
afterEach(() => {
	cleanup();
	queryClient.clear();
	vi.clearAllMocks();
});

const show = () =>
	render(
		Panel,
		{ open: true, workspaceId: 'ws', publicationId: 'post' },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);

it('saves what one post does differently', async () => {
	show();
	await page.getByRole('switch', { name: 'Reply to new comments' }).click();
	await page.getByRole('radio', { name: 'Send automatically' }).click();
	await page.getByRole('textbox', { name: 'Notes for this post' }).fill('Both endings are up.');
	await page.getByRole('radio', { name: 'Instead of the default context' }).click();
	await page.getByLabelText('Model', { exact: true }).click();
	await page.getByRole('option', { name: 'quick-model' }).click();
	await page.getByRole('button', { name: 'Turn on automatic replies' }).click();
	await vi.waitFor(() => expect(put).toHaveBeenCalledOnce());
	expect(put.mock.calls[0]?.[1]).toHaveProperty('body', {
		enabled: true,
		context: 'Both endings are up.',
		context_mode: 'replace',
		model: 'quick-model',
		delivery: 'automatic'
	});
	await expect.element(page.getByTestId('comment-replies-panel')).not.toBeInTheDocument();
});

it('names the default model and takes any other name', async () => {
	show();
	const model = page.getByLabelText('Model', { exact: true });
	await expect.element(model).toHaveTextContent('Default (house-model)');
	await model.click();
	await page.getByRole('option', { name: 'Another model…' }).click();
	await page.getByRole('textbox', { name: 'Model name' }).fill('brand-new');
	await page.getByRole('button', { name: 'Save changes' }).click();
	await vi.waitFor(() => expect(put).toHaveBeenCalledOnce());
	expect(put.mock.calls[0]?.[1]).toHaveProperty('body.model', 'brand-new');
});

it('tries a comment with unsaved settings', async () => {
	show();
	await page.getByRole('textbox', { name: 'Notes for this post' }).fill('A new fact.');
	await page.getByRole('textbox', { name: 'Try a comment' }).fill('Who was it?');
	await page.getByRole('button', { name: 'Try it' }).click();
	await expect.element(page.getByText('It was the conductor.')).toBeVisible();
	expect(post.mock.calls[0]?.[1]).toMatchObject({
		body: {
			comment: 'Who was it?',
			settings: { context: 'A new fact.' }
		}
	});
	expect(put).not.toHaveBeenCalled();
	await page.getByRole('textbox', { name: 'Notes for this post' }).fill('Another fact.');
	await expect.element(page.getByText('It was the conductor.')).not.toBeInTheDocument();
});

it('says when a comment would be left for a person', async () => {
	written = 'NEEDS_HUMAN';
	show();
	await page.getByRole('textbox', { name: 'Try a comment' }).fill('Buy followers');
	await page.getByRole('button', { name: 'Try it' }).click();
	await expect
		.element(page.getByText('The AI would leave this comment in Inbox for you.'))
		.toBeVisible();
});
