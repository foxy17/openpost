import type { Run, Step } from './api';
import { actions, stepDisplayName } from './catalog';
import { authoredCode, stepLocations } from './operations';
import { referenceTokens, referenceParts } from './reference-path';

export type SaveKind = 'create_draft' | 'save_idea';

/** The results both kinds share. Anything else would break when the kind changes. */
const shared = new Set(['title', 'text']);

function needsKind(reader: Step, id: string): boolean {
	const paths = Object.entries({ ...reader.inputs, ...reader.redo_when })
		.filter(([key]) => !authoredCode(reader, key))
		.flatMap(([, value]) =>
			value.reference
				? [value.reference]
				: [...JSON.stringify(value.literal ?? '').matchAll(referenceTokens())].map(
						([, path]) => path
					)
		);
	return paths.some((path) => {
		const [root, field] = referenceParts(path) ?? [];
		return root === id && !shared.has(field ?? '');
	});
}

/** A draft can become an idea, or an idea a draft, until a later step depends on which it is. */
export function canSwitchSave(steps: Step[] | null | undefined, step: Step): boolean {
	if (step.kind !== 'create_draft' && step.kind !== 'save_idea') return false;
	if (step.inputs.source_publication_id) return false;
	return ![...stepLocations(steps)].some((location) => needsKind(location.step, step.id));
}

/** Changes where a step saves. Its words stay. `settings` restores what the new place had before. */
export function switchSave(step: Step, kind: SaveKind, settings: Step['inputs'] = {}) {
	const { title, text } = step.inputs;
	const named = stepDisplayName(step) !== actions[step.kind].label();
	step.kind = kind;
	if (!named) step.name = actions[kind].label();
	step.inputs = {
		...(kind === 'save_idea' ? { type: { literal: 'video' } } : { account_ids: { literal: [] } }),
		...settings,
		...(title && { title }),
		...(text && { text })
	};
}

type StepResult = NonNullable<Run['steps']>[number];
type Saved = Pick<StepResult, 'kind' | 'state' | 'inputs' | 'output'>;

/** Where to open what a finished step saved. A preview saves nothing. */
export function savedLink({ kind, state, inputs, output }: Saved): string | undefined {
	if (state !== 'succeeded' || output?.preview) return;
	const id = kind === 'schedule' ? inputs?.publication_id : output?.id;
	if (!id) return;
	const path = encodeURIComponent(String(id));
	if (kind === 'save_idea') return `/ideas#scratch-${path}`;
	if (['create_draft', 'build_draft', 'schedule'].includes(kind)) return `/publications/${path}`;
}
