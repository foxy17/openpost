import { QueryClientProvider } from '@tanstack/svelte-query';
import type { PostGrowth as Growth } from '@openpost/query-catalog';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { cleanup, render } from 'vitest-browser-svelte';
import { client } from '#lib/api/client.ts';
import { queryClient } from '#lib/query/client.ts';
import PostGrowth from './post-growth.svelte';
import '../../layout.css';

// Dates gain a year once they are far from today.
beforeEach(() => {
	vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-29T00:00:00Z') });
});
afterEach(() => {
	cleanup();
	vi.useRealTimers();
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
	const readout = page.getByTestId('post-growth-readout');
	await page.getByRole('group', { name: 'Views', exact: true }).click();
	await userEvent.keyboard('{End}');
	await expect.element(readout).toHaveTextContent('130 · Dec 28, 5:00 PM');

	await page.getByRole('button', { name: 'Per hour' }).click();
	await page.getByRole('group', { name: 'Views, Per hour' }).click();
	await userEvent.keyboard('{Home}{ArrowRight}');
	await expect
		.element(readout)
		.toHaveTextContent('About +60 from Dec 28, 3:00 PM to Dec 28, 4:00 PM');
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

it('gives the hourly rate of a bar that is not one whole hour', async () => {
	show([{ ...reel, points: [reading('15:00', { views: 40 }), reading('15:30', { views: 60 })] }]);
	await page.getByRole('button', { name: 'Per hour' }).click();
	await page.getByRole('group', { name: 'Views, Per hour' }).click();
	await userEvent.keyboard('{End}');
	await expect
		.element(page.getByTestId('post-growth-readout'))
		.toHaveTextContent('About +20 from Dec 28, 3:00 PM to Dec 28, 3:30 PM, +40 per hour');
});

it('dates a number by its own last reading', async () => {
	const missing = reading('18:00', { views: 150 });
	show([{ ...reel, points: [...reel.points, missing] }]);
	await expect.element(page.getByText(/^Checked Dec 28, 6:00 PM/)).toBeVisible();
	await page.getByRole('tab', { name: /Average view duration/ }).click();
	await expect.element(page.getByText(/^Checked Dec 28, 5:00 PM/)).toBeVisible();
});

it('says when the chart will appear', async () => {
	show([{ ...reel, points: [reading('15:00', { skip_rate: 4000 })] }]);
	await expect.element(page.getByText('Growth appears after the second reading.')).toBeVisible();
});

it('shows nothing for a post without readings', async () => {
	show([]);
	await vi.waitFor(() => expect(queryClient.isFetching()).toBe(0));
	expect(client.GET).toHaveBeenCalledOnce();
	await expect.element(page.getByTestId('post-growth')).not.toBeInTheDocument();
});
