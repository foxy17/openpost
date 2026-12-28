import type { Step, WorkflowData } from './api';
import { outputFields, type Reference } from './fields';
import { locateStep, stepLocations } from './operations';
import { appendReferencePath, referenceParts } from './reference-path';
import { m } from '#lib/paraglide/messages.js';

export const MAX_ROUNDS = 5;

type Repeat = NonNullable<Step['repeat']>;

/** Steps that may run many times. Matches repeatableKinds in repeat.go. */
const repeatable = new Set<Step['kind']>([
	'ai_text',
	'ai_decision',
	'condition',
	'code',
	'http_request',
	'read_feed',
	'set_fields',
	'text',
	'parse_json',
	'list_filter',
	'list_sort',
	'list_limit',
	'merge',
	'date',
	'tracking_link'
]);

export function newRepeat(): Repeat {
	return { max_rounds: 3, check: 'comparison', on_exhausted: 'continue', start: {} };
}

export function canRepeat(step: Step): boolean {
	return [...stepLocations([step])].every(({ step }) => repeatable.has(step.kind));
}

/** The place of steps that can go into one new block: next to each other, once, in one list. */
function wrappable(steps: Step[] | null | undefined, ids: readonly string[]) {
	const places = ids.flatMap((id) => locateStep(steps ?? [], id) ?? []);
	const { siblings } = places[0] ?? {};
	if (!siblings || places.length !== ids.length) return undefined;
	const first = Math.min(...places.map((place) => place.index));
	const run = siblings.slice(first, first + ids.length);
	const fits =
		run.length === ids.length &&
		run.every((step) => ids.includes(step.id) && canRepeat(step)) &&
		!enclosingRepeat(steps, run[0].id);
	return fits ? { siblings, first, run } : undefined;
}

export function canWrap(steps: Step[] | null | undefined, ids: readonly string[]): boolean {
	return wrappable(steps, ids) !== undefined;
}

/** Puts the steps into a block in their place. What later steps read from them stays valid. */
export function wrapInRepeat(
	steps: Step[] | null | undefined,
	ids: readonly string[],
	block: Step
): boolean {
	const place = wrappable(steps, ids);
	if (!place) return false;
	place.siblings.splice(place.first, place.run.length, { ...block, then: place.run });
	return true;
}

export function canRepeatKind(kind: Step['kind']): boolean {
	return repeatable.has(kind);
}

/** The block that runs this step again. The block itself and its ending run once. */
export function enclosingRepeat(steps: Step[] | null | undefined, id: string): Step | undefined {
	for (const { step } of stepLocations(steps))
		if (step.kind === 'repeat' && locateStep(step.then ?? [], id)) return step;
}

/** Only steps placed directly in a block can keep their last result. */
export function canKeepResult(repeat: Step | undefined, step: Step): boolean {
	return (
		step.kind !== 'condition' &&
		step.kind !== 'ai_decision' &&
		Boolean(repeat?.then?.some((child) => child.id === step.id))
	);
}

/** Drops settings that stopped applying when a step moved or went away. */
export function tidyRepeats(steps: Step[] | null | undefined) {
	const repeated = new Set<Step>();
	const known = new Set([...stepLocations(steps)].map(({ step }) => step.id));
	for (const { step } of stepLocations(steps)) {
		if (step.kind !== 'repeat') continue;
		const body = new Set((step.then ?? []).map((child) => child.id));
		for (const child of step.then ?? []) repeated.add(child);
		if (step.repeat?.start)
			step.repeat.start = Object.fromEntries(
				Object.entries(step.repeat.start).filter(([id, start]) => body.has(id) && known.has(start))
			);
	}
	for (const { step } of stepLocations(steps)) if (!repeated.has(step)) delete step.redo_when;
}

function previousReferences(repeat: Step, child: Step): Reference[] {
	return outputFields(child).map(({ name, dynamic }) => ({
		value: appendReferencePath(`${repeat.id}.previous.${child.id}`, name),
		label: `${m.workflows_repeat_last({ step: child.name })}: ${name}`,
		dynamic
	}));
}

/** What the repeated steps can use besides the steps before the block. */
export function roundReferences(repeat: Step, before: Reference[]): Reference[] {
	const starts = repeat.repeat?.start ?? {};
	const earlier = new Set(before.map((item) => item.value));
	return [
		...['round', 'feedback'].map((name) => ({
			value: `${repeat.id}.${name}`,
			label: `${repeat.name}: ${name}`
		})),
		...(repeat.then ?? []).flatMap((child) =>
			previousReferences(repeat, child).filter((item) =>
				// The first round has no last result, so another step must have the same value.
				earlier.has(starts[child.id] + item.value.slice(`${repeat.id}.previous.${child.id}`.length))
			)
		)
	];
}

/**
 * A redo rule is decided before its round starts, so it reads the last round in
 * full and nothing from this one. It never runs in the first round.
 */
export function redoReferences(repeat: Step, references: Reference[]): Reference[] {
	const last = (repeat.then ?? []).flatMap((child) => previousReferences(repeat, child));
	const replaced = new Set(last.map((item) => item.value));
	const body = new Set([...stepLocations(repeat.then)].map(({ step }) => step.id));
	return [
		...references.filter(
			({ value }) => !replaced.has(value) && !body.has(referenceParts(value)?.[0] ?? value)
		),
		...last
	];
}

/** Steps before the block that can stand in for a last result in the first round. */
export function firstRoundSteps(repeat: Step, references: Reference[]): string[] {
	const own = new Set([repeat.id, 'source']);
	for (const { step } of stepLocations(repeat.then)) own.add(step.id);
	const earlier = references.map((item) => referenceParts(item.value)?.[0] ?? item.value);
	return [...new Set(earlier)].filter((id) => !own.has(id));
}

/** The values of a first round, for testing one repeated step on its own. */
export function roundData(repeat: Step, data: WorkflowData) {
	return {
		round: 1,
		feedback: '',
		previous: Object.fromEntries(
			Object.entries(repeat.repeat?.start ?? {}).map(([id, start]) => [id, data[start]])
		)
	};
}

/** Problems with the block itself. Its check is validated like any other field. */
export function repeatIssues(step: Step, references: Reference[]) {
	if (step.kind !== 'repeat') return [];
	const earlier = new Set(firstRoundSteps(step, references));
	const issues: { field: string; message: string }[] = [];
	const rounds = step.repeat?.max_rounds ?? 0;
	if (rounds < 1 || rounds > MAX_ROUNDS)
		issues.push({
			field: 'max_rounds',
			message: m.workflows_repeat_rounds_missing({ count: MAX_ROUNDS })
		});
	if (!step.then?.length) issues.push({ field: 'then', message: m.workflows_repeat_empty() });
	if (step.repeat?.on_exhausted === 'steps' && !step.else?.length)
		issues.push({ field: 'on_exhausted', message: m.workflows_route_fallback_empty() });
	if (Object.values(step.repeat?.start ?? {}).some((id) => !earlier.has(id)))
		issues.push({ field: 'start', message: m.workflows_repeat_start_missing() });
	return issues;
}
