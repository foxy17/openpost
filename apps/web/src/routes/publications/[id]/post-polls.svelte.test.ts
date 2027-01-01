import { QueryClientProvider } from '@tanstack/svelte-query';
import type { PostPoll } from '@openpost/query-catalog';
import { afterEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { cleanup, render } from 'vitest-browser-svelte';
import { client } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import PostPolls from './post-polls.svelte';
import '../../layout.css';

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	queryClient.clear();
});

const now = Date.now();
const hour = 3_600_000;
const poll: PostPoll = {
	rendition_id: 'reel',
	account_id: 'account',
	platform: 'instagram',
	checked_at: new Date(now).toISOString(),
	ends_at: new Date(now + hour).toISOString(),
	total_votes: 1240,
	options: [
		{ text: 'Let her in', share: 0.38 },
		{ text: 'Trust the dog', share: 0.62 }
	]
};

function show(items: PostPoll[]) {
	// SAFETY: The body is what the poll endpoint answers with.
	vi.spyOn(client, 'GET').mockResolvedValue({ data: { items }, response: new Response() } as never);
	return render(
		PostPolls,
		{
			workspaceId: 'w',
			publicationId: 'p',
			accountLabel: (id: string) => id,
			timeZone: 'UTC',
			now
		},
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
}

it('shows how people voted and that voting is still open', async () => {
	await page.viewport(390, 844);
	show([poll]);
	const answers = page.getByRole('listitem');
	await expect.element(answers.nth(0)).toHaveTextContent('Let her in 38%');
	await expect.element(answers.nth(1)).toHaveTextContent('Trust the dog 62%');
	await expect
		.element(page.getByRole('progressbar', { name: 'Trust the dog' }))
		.toHaveAttribute('aria-valuenow', '62');
	await expect.element(page.getByText(/1,240 votes · Voting ends/)).toBeVisible();
	expect(answers.nth(1).element().querySelector('.font-semibold')).not.toBeNull();
	expect(answers.nth(0).element().querySelector('.font-semibold')).toBeNull();
});

it('says when voting has ended, or never ends', async () => {
	show([
		{ ...poll, total_votes: 1, ends_at: new Date(now - hour).toISOString() },
		{ ...poll, rendition_id: 'second', account_id: 'other', ends_at: undefined }
	]);
	await expect.element(page.getByText(/1 vote · Voting ended/)).toBeVisible();
	await expect.element(page.getByText(/Voting stays open/)).toBeVisible();
	await expect.element(page.getByText('other', { exact: true })).toBeVisible();
});

it('keeps a close vote apart', async () => {
	show([{ ...poll, options: poll.options.map((o, i) => ({ ...o, share: i ? 0.504 : 0.496 })) }]);
	await expect.element(page.getByText('50.4%')).toBeVisible();
	await expect.element(page.getByText('49.6%')).toBeVisible();
});

it('names no leader before the first vote', async () => {
	show([{ ...poll, total_votes: 0, options: poll.options.map((o) => ({ ...o, share: 0 })) }]);
	await expect.element(page.getByText(/0 votes/)).toBeVisible();
	expect(page.getByTestId('post-polls').element().querySelector('li .font-semibold')).toBeNull();
});

it('shows nothing for a post without a poll', async () => {
	show([]);
	await vi.waitFor(() => expect(queryClient.isFetching()).toBe(0));
	expect(client.GET).toHaveBeenCalledOnce();
	await expect.element(page.getByTestId('post-polls')).not.toBeInTheDocument();
});
