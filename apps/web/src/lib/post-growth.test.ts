import { describe, expect, it } from 'vitest';
import type { PostGrowth } from '@openpost/query-catalog';
import { growthMetrics, hourlySteps, readingsOf, stepHours, totalSteps } from './post-growth.ts';

const start = Date.parse('2026-12-28T14:00:00Z');
const hour = 3_600_000;
const growth = (...points: [hours: number, metrics: Record<string, number>][]): PostGrowth => ({
	rendition_id: 'reel',
	account_id: 'account',
	platform: 'instagram',
	published_at: new Date(start).toISOString(),
	metric_metadata: {
		...Object.fromEntries(
			['views', 'viewers'].map((key) => [key, { unit: 'count', aggregation: 'lifetime_total' }])
		),
		average_view_duration: { unit: 'milliseconds', aggregation: 'current_snapshot' }
	},
	points: points.map(([hours, metrics]) => ({
		captured_at: new Date(start + hours * hour).toISOString(),
		metrics
	}))
});

describe('post growth', () => {
	it('puts the reel numbers first and hides wider totals that add nothing', () => {
		const reel = growth([
			1,
			{ likes: 2, total_views: 40, total_likes: 5, views: 40, skip_rate: 4100, facebook_views: 3 }
		]);
		expect(growthMetrics(reel)).toEqual([
			'views',
			'skip_rate',
			'likes',
			'total_likes',
			'facebook_views'
		]);
	});

	it('starts a total at zero, but not an average or a number first read later', () => {
		const reel = growth(
			[1, { views: 40, average_view_duration: 9000 }],
			[2, { views: 90, average_view_duration: 9500, viewers: 80 }]
		);
		expect(readingsOf(reel, 'views').map(({ value }) => value)).toEqual([0, 40, 90]);
		expect(readingsOf(reel, 'average_view_duration').map(({ value }) => value)).toEqual([
			9000, 9500
		]);
		expect(readingsOf(reel, 'viewers').map(({ value }) => value)).toEqual([80]);
	});

	it('spreads a gain over the hours between two uneven readings', () => {
		const readings = readingsOf(growth([1, { views: 40 }], [4, { views: 100 }]), 'views');
		const totals = totalSteps(readings, 1);
		expect(totals.map(({ value }) => value)).toEqual([0, 40, 60, 80, 100]);
		expect(totals.map(({ measured }) => measured)).toEqual([true, true, false, false, true]);
		expect(hourlySteps(readings, 1).map(({ value }) => value)).toEqual([40, 20, 20, 20]);
	});

	it('keeps the last short step a rate per hour', () => {
		const readings = readingsOf(growth([1, { views: 20 }], [1.5, { views: 30 }]), 'views');
		expect(hourlySteps(readings, 1).map(({ value }) => value)).toEqual([20, 20]);
	});

	it('gives a wide bar its own gain, not the gain of the hour in its middle', () => {
		const readings = readingsOf(
			growth([1, { views: 10 }], [2, { views: 100 }], [3, { views: 100 }]),
			'views'
		);
		const [bar] = hourlySteps(readings, 3);
		expect(bar).toMatchObject({ at: start, end: start + 3 * hour, gained: 100 });
		expect(bar?.value).toBeCloseTo(33.3, 1);
	});

	it('does not invent a start for a post first read days later', () => {
		const late = growth([100, { views: 48_000 }], [101, { views: 48_010 }]);
		expect(readingsOf(late, 'views').map(({ value }) => value)).toEqual([48_000, 48_010]);
		expect(readingsOf(growth([1, { views: 40 }]), 'views')).toHaveLength(1);
	});

	it('keeps a wider total that once differed', () => {
		const reel = growth([1, { views: 40, total_views: 45 }], [2, { views: 90, total_views: 90 }]);
		expect(growthMetrics(reel)).toContain('total_views');
	});

	it('widens the steps when a month would not fit', () => {
		const readings = readingsOf(growth([1, { views: 1 }], [30 * 24, { views: 9 }]), 'views');
		expect(stepHours(readings, 100)).toBe(12);
		expect(stepHours(readings.slice(0, 2), 100)).toBe(1);
	});

	it('stays within the room there is for a post that is years old', () => {
		const readings = readingsOf(growth([1, { views: 1 }], [5 * 8760, { views: 9 }]), 'views');
		const bars = hourlySteps(readings, stepHours(readings, 30));
		expect(bars.length).toBeGreaterThan(20);
		expect(bars.length).toBeLessThanOrEqual(30);
	});

	it('draws nothing from a single reading', () => {
		const readings = readingsOf(growth([1, { skip_rate: 4000 }]), 'skip_rate');
		expect(totalSteps(readings, 1)).toEqual([]);
		expect(hourlySteps(readings, 1)).toEqual([]);
	});
});
