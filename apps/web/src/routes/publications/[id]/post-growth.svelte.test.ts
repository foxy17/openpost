import { QueryClientProvider } from '@tanstack/svelte-query';
import type { PostGrowth as Growth } from '@openpost/query-catalog';
import { afterEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { cleanup, render } from 'vitest-browser-svelte';
import { client } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import PostGrowth from './post-growth.svelte';
import '../../layout.css';

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	queryClient.clear();
});

const reading = (time: string, metrics: Record<string, number>) => ({
	captured_at: `2026-12-28T${time}:00Z`,
	metrics
});
const reel: Growth = {
	rendition_id: 'reel',
	account_id: 'account',
	platform: 'instagram',
	published_at: '2026-12-28T14:00:00Z',
	metric_metadata: {
		views: { unit: 'count', aggregation: 'lifetime_total' },
		average_view_duration: { unit: 'milliseconds', aggregation: 'current_snapshot' },
		skip_rate: { unit: 'basis_points', aggregation: 'current_snapshot' }
	},
	points: [
		reading('15:00', { views: 40, average_view_duration: 9000 }),
		reading('16:00', { views: 100, average_view_duration: 9500, skip_rate: 4137 }),
		reading('17:00', { views: 130, average_view_duration: 9800, skip_rate: 4000 })
	]
};

function show(items: Growth[]) {
	// SAFETY: The body is what the growth endpoint answers with.
	vi.spyOn(client, 'GET').mockResolvedValue({ data: { items }, response: new Response() } as never);
	return render(
		PostGrowth,
		{ workspaceId: 'w', publicationId: 'p', accountLabel: () => 'Pick', timeZone: 'UTC' },
		{ wrapper: QueryClientProvider, wrapperProps: { client: queryClient } }
	);
}

it('reads out what was gained between two readings', async () => {
	await page.viewport(390, 844);
	show([reel]);
	await expect.element(page.getByRole('tab', { name: /Views/ })).toHaveTextContent('130');
	await page.getByRole('button', { name: 'Per hour' }).click();
	const chart = page.getByRole('group', { name: 'Views, Per hour' });
	await chart.click();
	await expect
		.element(page.getByTestId('post-growth-readout'))
		.toHaveTextContent(/^About \+\d+ from Dec 28, .+ to Dec 28, .+ PM$/);
	expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
});

it('shows watch time in seconds and skip rate as a percentage, without a gain per hour', async () => {
	await page.viewport(1000, 800);
	show([reel]);
	const watch = page.getByRole('tab', { name: /Average view duration/ });
	await expect.element(watch).toHaveTextContent('9.8s');
	await expect.element(page.getByRole('tab', { name: /Skip rate/ })).toHaveTextContent('40%');
	await watch.click();
	await expect.element(watch).toHaveAttribute('aria-selected', 'true');
	await expect.element(page.getByRole('button', { name: 'Per hour' })).not.toBeInTheDocument();
});

it('says when the chart will appear, and shows nothing for posts without readings', async () => {
	const one = show([{ ...reel, points: [reading('15:00', { skip_rate: 4000 })] }]);
	await expect.element(page.getByText('Growth appears after the second reading.')).toBeVisible();
	await one.unmount();
	queryClient.clear();
	show([]);
	await vi.waitFor(() => expect(client.GET).toHaveBeenCalled());
	await expect.element(page.getByTestId('post-growth')).not.toBeInTheDocument();
});
