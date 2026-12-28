/** Turns a post's stored readings into evenly spaced steps for the Growth chart. */
import type { PostGrowth } from '@openpost/query-catalog';

const HOUR = 3_600_000;

export type GrowthUnit = 'count' | 'duration' | 'rate';
export type Reading = { at: number; value: number };
/** One position on the chart, with the readings on either side of it. */
export type GrowthStep = { at: number; value: number; before: Reading; after: Reading };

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
const units = new Map<string, GrowthUnit>([
	['average_view_duration', 'duration'],
	['total_watch_time', 'duration'],
	['skip_rate', 'rate']
]);

export const growthUnit = (metric: string): GrowthUnit => units.get(metric) ?? 'count';
/** An average or a rate moves both ways, so it has no gain per hour. */
export const accumulates = (metric: string) =>
	metric !== 'average_view_duration' && metric !== 'skip_rate';

export function growthMetrics(points: PostGrowth['points']): string[] {
	const latest = new Map(points.flatMap((point) => Object.entries(point.metrics)));
	const rank = (metric: string) => (order.indexOf(metric) + 1 || order.length + 1) - 1;
	return [...latest.keys()]
		.filter((metric) => {
			const base = wider.get(metric);
			return !base || latest.get(metric) !== latest.get(base);
		})
		.toSorted((left, right) => rank(left) - rank(right));
}

/** A total starts at zero when the post goes live. A metric added later starts where it was first read. */
export function readingsOf(growth: PostGrowth, metric: string): Reading[] {
	const readings = growth.points.flatMap(({ captured_at, metrics }) => {
		const value = metrics[metric];
		return value === undefined ? [] : [{ at: Date.parse(captured_at), value }];
	});
	const published = Date.parse(growth.published_at);
	const first = readings[0];
	const measuredFromStart = growth.points[0]?.metrics[metric] !== undefined;
	if (first && first.at > published && accumulates(metric) && measuredFromStart)
		readings.unshift({ at: published, value: 0 });
	return readings;
}

/** Hours per step: one, unless that leaves too little room for each. */
export function stepHours(readings: readonly Reading[], maxSteps: number): number {
	const hours = ((readings.at(-1)?.at ?? 0) - (readings[0]?.at ?? 0)) / HOUR;
	return [1, 3, 6, 12, 24].find((size) => hours / size <= maxSteps) ?? 48;
}

function valueAt(at: number, { before, after }: Pick<GrowthStep, 'before' | 'after'>) {
	if (after.at === before.at) return after.value;
	return before.value + ((after.value - before.value) * (at - before.at)) / (after.at - before.at);
}

function around(readings: readonly Reading[], at: number) {
	const index = readings.findIndex((reading) => reading.at >= at);
	const after = readings[index] ?? readings.at(-1)!;
	return { before: readings[Math.max(0, index - 1)] ?? after, after };
}

/** The running total. Between two readings the line is straight. */
export function totalSteps(readings: readonly Reading[], hours: number): GrowthStep[] {
	const first = readings[0];
	const last = readings.at(-1);
	if (!first || !last || first === last) return [];
	const steps: GrowthStep[] = [];
	for (let at = first.at; at < last.at; at += hours * HOUR) {
		const sides = around(readings, at);
		steps.push({ at, value: valueAt(at, sides), ...sides });
	}
	return [...steps, { at: last.at, value: last.value, ...around(readings, last.at) }];
}

/** The average gain per hour within each step. */
export function hourlySteps(readings: readonly Reading[], hours: number): GrowthStep[] {
	const first = readings[0];
	const last = readings.at(-1);
	if (!first || !last || first === last) return [];
	const steps: GrowthStep[] = [];
	for (let at = first.at; at < last.at; at += hours * HOUR) {
		const end = Math.min(last.at, at + hours * HOUR);
		const gained = valueAt(end, around(readings, end)) - valueAt(at, around(readings, at));
		steps.push({
			at,
			value: gained / ((end - at) / HOUR),
			...around(readings, at + (end - at) / 2)
		});
	}
	return steps;
}
