/** Turns a post's stored readings into evenly spaced steps for the Growth chart. */
import type { PostGrowth } from '@openpost/query-catalog';

const HOUR = 3_600_000;

export type Reading = { at: number; value: number };
/** One position on the running total, with the reading nearest to it. */
export type TotalStep = { at: number; value: number; nearest: Reading };
/** One bar: what was gained from `at` to `end`, as an hourly average. */
export type HourlyStep = { at: number; end: number; value: number; gained: number };

/** What a reel is judged by comes first. Anything else a network sends follows. */
const order = [
	'views',
	'average_view_duration',
	'skip_rate',
	'reach',
	'likes',
	'comments',
	'shares',
	'saves',
	'reposts',
	'total_watch_time',
	'viewers',
	'total_interactions'
];
/** Totals that also count ads and Facebook. They say nothing new until they differ. */
const wider = new Map([
	['total_views', 'views'],
	['total_viewers', 'viewers'],
	['total_likes', 'likes'],
	['total_comments', 'comments'],
	['crossposted_views', 'views']
]);
/** Only a lifetime total adds up. An average or a rate moves both ways. */
export const accumulates = (growth: PostGrowth, metric: string) =>
	growth.metric_metadata[metric]?.aggregation === 'lifetime_total';

export function growthMetrics({ points }: PostGrowth): string[] {
	const seen = new Set(points.flatMap(({ metrics }) => Object.keys(metrics)));
	const rank = (metric: string) => (order.indexOf(metric) + 1 || order.length + 1) - 1;
	return [...seen]
		.filter((metric) => {
			const base = wider.get(metric);
			return (
				!base ||
				points.some(
					({ metrics }) => metrics[metric] !== undefined && metrics[metric] !== metrics[base]
				)
			);
		})
		.toSorted((left, right) => rank(left) - rank(right));
}

/**
 * A total starts at zero when the post goes live, if reading began within a day of it. Later
 * than that, the start would only be a guess.
 */
export function readingsOf(growth: PostGrowth, metric: string): Reading[] {
	const readings = growth.points.flatMap(({ captured_at, metrics }) => {
		const value = metrics[metric];
		return value === undefined ? [] : [{ at: Date.parse(captured_at), value }];
	});
	const published = Date.parse(growth.published_at);
	const [first, second] = readings;
	if (
		first &&
		second &&
		first.at > published &&
		first.at - published <= 24 * HOUR &&
		accumulates(growth, metric)
	)
		readings.unshift({ at: published, value: 0 });
	return readings;
}

/** Hours per step: one, unless that leaves too little room for each. */
export function stepHours(readings: readonly Reading[], maxSteps: number): number {
	const hours = ((readings.at(-1)?.at ?? 0) - (readings[0]?.at ?? 0)) / HOUR;
	return [1, 3, 6, 12, 24].find((size) => hours / size <= maxSteps) ?? 48;
}

/** The value at a moment. Between two readings the line is straight. */
function valueAt(readings: readonly Reading[], at: number): number {
	const index = readings.findIndex((reading) => reading.at >= at);
	const after = readings[index] ?? readings.at(-1)!;
	const before = readings[index - 1] ?? after;
	if (after.at === before.at) return after.value;
	return before.value + ((after.value - before.value) * (at - before.at)) / (after.at - before.at);
}

/** Moments an even step apart, ending on the last reading. */
function moments(readings: readonly Reading[], hours: number): number[] {
	const first = readings[0]?.at ?? 0;
	const last = readings.at(-1)?.at ?? 0;
	if (last <= first) return [];
	const count = Math.ceil((last - first) / (hours * HOUR));
	return [...Array.from({ length: count }, (_, index) => first + index * hours * HOUR), last];
}

export function totalSteps(readings: readonly Reading[], hours: number): TotalStep[] {
	return moments(readings, hours).map((at) => ({
		at,
		value: valueAt(readings, at),
		nearest: readings.reduce((best, reading) =>
			Math.abs(reading.at - at) < Math.abs(best.at - at) ? reading : best
		)
	}));
}

export function hourlySteps(readings: readonly Reading[], hours: number): HourlyStep[] {
	const at = moments(readings, hours);
	return at.slice(1).map((end, index) => {
		const start = at[index]!;
		const gained = valueAt(readings, end) - valueAt(readings, start);
		return { at: start, end, gained, value: gained / ((end - start) / HOUR) };
	});
}
