import { z } from 'zod';
import type { components } from '#lib/api/types.js';
import { getLocaleTag } from '#lib/i18n.ts';
import { formatClockTime, formatDateTime } from '#lib/relative-time.ts';
import { m } from '#lib/paraglide/messages.js';
import { findStep } from './catalog';
import type { Run, Step } from './api';
import { stepLocations } from './operations';

type RunSummary = components['schemas']['WorkflowRunSummary'];
type RunLike = Pick<Run, 'state' | 'mode' | 'definition'>;

const commentActions = new Set<Step['kind']>([
	'comment_reply',
	'private_comment_reply',
	'comment_handoff'
]);

export function runFinished(state: string): boolean {
	return state === 'succeeded' || state === 'failed' || state === 'cancelled';
}

/** Comment replies hold one claim per comment, so only their original run may answer it. */
export function canRetryRun(run: RunLike, role: string | undefined): boolean {
	return (
		runFinished(run.state) &&
		run.mode !== 'test' &&
		run.definition.source.kind !== 'comment_received' &&
		![...stepLocations(run.definition.steps)].some(({ step }) => commentActions.has(step.kind)) &&
		(role === 'admin' || (run.mode === 'preview' && role === 'editor'))
	);
}

/** What a completed live run left behind, from its last lasting action. */
export function runResult(run: Pick<RunSummary, 'definition' | 'steps'>): string {
	const done = (run.steps ?? [])
		.filter((step) => step.state === 'succeeded')
		.map((step) => findStep(run.definition.steps, step.step_id)?.kind);
	if (done.includes('schedule')) return m.workflows_result_scheduled();
	if (done.includes('create_draft') || done.includes('build_draft'))
		return m.publication_draft_created();
	if (
		done.includes('reply') ||
		done.includes('comment_reply') ||
		done.includes('private_comment_reply')
	)
		return m.workflows_result_replied();
	return m.common_completed();
}

/** The clock time today, with its date on any other day. */
export function formatStepTime(value: string | null | undefined): string {
	const date = new Date(value ?? '');
	if (Number.isNaN(date.getTime())) return '';
	if (date.toDateString() === new Date().toDateString()) return formatClockTime(date);
	return formatDateTime(date);
}

/** How long a step took, or nothing when the run did not record it. */
export function formatDuration(step: {
	started_at?: string | null;
	completed_at?: string | null;
}): string {
	const taken = Date.parse(step.completed_at ?? '') - Date.parse(step.started_at ?? '');
	if (!Number.isFinite(taken) || taken < 0) return '';
	const [value, unit] =
		taken < 1000
			? [Math.max(1, taken), 'millisecond']
			: taken < 60_000
				? [taken / 1000, 'second']
				: [taken / 60_000, 'minute'];
	return new Intl.NumberFormat(getLocaleTag(), {
		style: 'unit',
		unit,
		unitDisplay: 'short',
		maximumFractionDigits: taken < 1000 ? 0 : 1
	}).format(value);
}

export type Round = { round: number; passed?: boolean; feedback: string };
const historySchema = z
	.array(z.object({ round: z.number(), passed: z.boolean(), feedback: z.string().catch('') }))
	.catch([]);

/** Every round of a block so far. The one still running has no verdict yet. */
export function repeatRounds(run: Pick<Run, 'steps'>, id: string): Round[] {
	const block = run.steps?.find((step) => step.step_id === id);
	const rounds: Round[] = historySchema.parse(block?.output?.history);
	const current = Number(block?.output?.round);
	if (block?.state !== 'succeeded' && current > rounds.length)
		rounds.push({ round: current, feedback: '' });
	return rounds;
}

type RoundResult = { step_id: string; round?: number };

/** One result for each step: the chosen round inside a block, or its last one. */
export function resultsAt<T extends RoundResult>(
	steps: readonly T[] | null | undefined,
	rounds: Readonly<Record<string, number>>,
	blockOf: (id: string) => string | undefined
): T[] {
	const results = new Map<string, T>();
	for (const result of steps ?? []) {
		const chosen = result.round && rounds[blockOf(result.step_id) ?? ''];
		if (!chosen || chosen === result.round) results.set(result.step_id, result);
	}
	return [...results.values()];
}

/** The whole time a finished run took, or how long it has been going. */
export function runDuration(run: Pick<RunSummary, 'created_at' | 'updated_at'>): string {
	return formatDuration({ started_at: run.created_at, completed_at: run.updated_at });
}

/** The most rounds any block of the run needed. */
export function roundsUsed(run: Pick<RunSummary, 'steps'>): number {
	return Math.max(0, ...(run.steps ?? []).map((step) => step.round ?? 0));
}
