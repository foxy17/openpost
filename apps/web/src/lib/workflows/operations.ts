import { referenceTokens, referenceParts } from './reference-path';
/* oxlint-disable anti-slop/no-runtime-typeof -- Workflow bindings contain authored JSON, including nested literal arrays and objects. */
import type { Step, Value } from './api';

type StepLocation = { step: Step; siblings: Step[]; index: number };

// Depth-first document order, including all branches. Binding scopes and graph
// layout still walk each path independently.
export function* stepLocations(siblings: Step[] | null | undefined): Generator<StepLocation> {
	if (!siblings) return;
	for (const [index, step] of siblings.entries()) {
		yield { step, siblings, index };
		if (step.then) yield* stepLocations(step.then);
		if (step.else) yield* stepLocations(step.else);
		for (const route of step.routes ?? []) yield* stepLocations(route.steps);
		yield* stepLocations(step.fallback_steps);
	}
}

export function locateStep(steps: Step[] | null, id: string) {
	for (const location of stepLocations(steps)) {
		if (location.step.id === id) return location;
	}
}

/** Programs may hold braces of their own and never take values from other steps. */
export function authoredCode(step: Step, input: string): boolean {
	return input === 'code' && (step.kind === 'code' || step.kind === 'python');
}

/** The start of a path to a repeated step's last result, in either spelling. */
const lastResult = /^(?:\.previous|\["previous"\])(?:\.[\w-]+|\["[^"]*"\])/;

// Duplicate a branch as one edit, preserving outside references and remapping
// references inside the copied subtree to the newly allocated step IDs.
export function duplicateStep(original: Step): Step {
	const copy = structuredClone(original);
	const ids = new Map<string, string>();
	for (const { step } of stepLocations([copy])) {
		ids.set(step.id, `step_${crypto.randomUUID().slice(0, 8)}`);
	}
	// A copied block reads the last results of its own copied steps.
	const repeated = new Map(
		[...stepLocations([original])]
			.filter(({ step }) => step.kind === 'repeat')
			.map(({ step }) => [step.id, new Set(step.then?.map((child) => child.id))])
	);
	function reference(path: string) {
		const [id, key, child] = referenceParts(path) ?? [];
		if (!id) return path;
		const rest = path.slice(id.length);
		const last = key === 'previous' && repeated.get(id)?.has(child) && ids.get(child);
		return `${ids.get(id) ?? id}${last ? rest.replace(lastResult, `.previous.${last}`) : rest}`;
	}
	function literal(value: Value['literal']): Value['literal'] {
		if (typeof value === 'string')
			return value.replace(referenceTokens(), (_token, path: string) => `{{${reference(path)}}}`);
		if (Array.isArray(value)) return value.map(literal);
		if (value && typeof value === 'object')
			return Object.fromEntries(Object.entries(value).map(([key, child]) => [key, literal(child)]));
		return value;
	}
	for (const { step } of stepLocations([copy])) {
		step.id = ids.get(step.id)!;
		if (step.repeat?.start)
			step.repeat.start = Object.fromEntries(
				Object.entries(step.repeat.start).map(([id, start]) => [
					ids.get(id) ?? id,
					ids.get(start) ?? start
				])
			);
		for (const value of Object.values(step.redo_when ?? {})) {
			if (value.reference) value.reference = reference(value.reference);
			else value.literal = literal(value.literal);
		}
		for (const [key, value] of Object.entries(step.inputs ?? {})) {
			if (authoredCode(step, key)) continue;
			if (value.reference) value.reference = reference(value.reference);
			else value.literal = literal(value.literal);
		}
	}
	return copy;
}

export type BranchPort = 'then' | 'else' | 'fallback_steps' | `route:${string}`;

export function branchSteps(step: Step, port: BranchPort): Step[] {
	if (port === 'then' || port === 'else' || port === 'fallback_steps') return (step[port] ??= []);
	const route = step.routes?.find((item) => port === `route:${item.id}`);
	if (!route) throw new Error('Unknown workflow route');
	return (route.steps ??= []);
}

export function testConfiguration(step: Step) {
	return {
		kind: step.kind,
		inputs: step.inputs ?? {},
		routes: step.routes?.map(({ id, label, description }) => ({ id, label, description })),
		minimum_probability: step.minimum_probability,
		minimum_margin: step.minimum_margin,
		fallback: step.fallback
	};
}
