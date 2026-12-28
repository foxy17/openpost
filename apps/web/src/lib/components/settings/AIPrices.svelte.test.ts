import { QueryClientProvider } from '@tanstack/svelte-query';
import { afterEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { cleanup, render } from 'vitest-browser-svelte';
import type { components } from '#lib/api/types.js';
import { client } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import AIPrices from './AIPrices.svelte';
import '../../../routes/layout.css';

type Status = components['schemas']['AIPriceStatus'];

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	queryClient.clear();
});

/** The client's answer to any price request. */
function answer(data: Status) {
	// SAFETY: Every price endpoint answers with the status given here.
	return { data, response: new Response() } as never;
}

const listed: Status['models'][number] = {
	model: 'gpt-6.2-sol',
	calls: 40,
	source: 'list',
	rates: { input: 2, output: 10, cached_input: 0.1 }
};
const start: Status = {
	automatic: true,
	failed: false,
	fetched_at: '2026-12-28T06:00:00Z',
	fillable: 0,
	models: [{ model: 'local/writer', calls: 3, source: '' }, listed]
};

it('sets a price for a model without one, then fills in this month', async () => {
	await page.viewport(390, 844);
	vi.spyOn(client, 'GET').mockResolvedValue(answer(start));
	const put = vi.spyOn(client, 'PUT').mockResolvedValue(
		answer({
			...start,
			fillable: 3,
			models: [
				listed,
				{ model: 'local/writer', calls: 3, source: 'manual', rates: { input: 0.5, output: 1.5 } }
			]
		})
	);
	const post = vi.spyOn(client, 'POST').mockResolvedValue(answer({ ...start, models: [listed] }));
	render(
		AIPrices,
		{ userID: 'operator' },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
	await expect.element(page.getByText('No price', { exact: true })).toBeVisible();
	await expect.element(page.getByText('$2 in · $10 out')).toBeVisible();
	await page.getByRole('button', { name: 'Set price for local/writer' }).click();
	await page.getByLabelText('Input', { exact: true }).fill('0.5');
	await page.getByLabelText('Output', { exact: true }).fill('1.5');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	expect(put).toHaveBeenCalledWith('/admin/ai-prices/model', {
		body: { model: 'local/writer', input: 0.5, output: 1.5 }
	});
	await expect.element(page.getByText('$0.50 in · $1.50 out')).toBeVisible();
	await page.getByRole('button', { name: 'Estimate 3 earlier calls' }).click();
	expect(post).toHaveBeenCalledWith('/admin/ai-prices/fill');
	await expect
		.element(page.getByRole('button', { name: 'Estimate 3 earlier calls' }))
		.not.toBeInTheDocument();
});

it('says when the prices could not be updated and lets the owner turn updates off', async () => {
	vi.spyOn(client, 'GET').mockResolvedValue(answer({ ...start, failed: true }));
	const put = vi.spyOn(client, 'PUT').mockResolvedValue(answer({ ...start, automatic: false }));
	render(
		AIPrices,
		{ userID: 'operator' },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
	await expect.element(page.getByText(/Last update failed/)).toBeVisible();
	await page.getByRole('switch', { name: 'Update prices daily' }).click();
	expect(put).toHaveBeenCalledWith('/admin/ai-prices/settings', { body: { automatic: false } });
	await expect.element(page.getByText(/Last update failed/)).not.toBeInTheDocument();
});
