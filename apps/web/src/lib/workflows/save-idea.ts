import type { Run, Step } from './api';
import { actions, stepDisplayName } from './catalog';
import { stepLocations } from './operations';
import { referenceTokens, referenceParts } from './reference-path';

export type SaveKind = 'create_draft' | 'save_idea';

/** Outputs that only a post has a use for. */
const postFields = new Set(['id', 'revision', 'status']);

function usesPost(reader: Step, id: string): boolean {
	const paths = Object.values({ ...reader.inputs, ...reader.redo_when }).flatMap((value) =>
		value.reference
			? [value.reference]
			: [...JSON.stringify(value.literal ?? '').matchAll(referenceTokens())].map(([, path]) => path)
	);
	return paths.some((path) => {
		const [root, field] = referenceParts(path) ?? [];
		return root === id && postFields.has(field ?? '');
	});
}

/** A draft can become an idea, or an idea a draft, until a later step uses the post. */
export function canSwitchSave(steps: Step[] | null | undefined, step: Step): boolean {
	if (step.kind !== 'create_draft' && step.kind !== 'save_idea') return false;
	if (step.inputs.source_publication_id) return false;
	return ![...stepLocations(steps)].some((location) => usesPost(location.step, step.id));
}

/** Changes where a step saves. Its words stay; settings only the old place had go. */
export function switchSave(step: Step, kind: SaveKind) {
	const { title, text } = step.inputs;
	const named = stepDisplayName(step) !== actions[step.kind].label();
	step.kind = kind;
	if (!named) step.name = actions[kind].label();
	step.inputs = {
		...(title && { title }),
		...(text && { text }),
		...(kind === 'save_idea' ? { type: { literal: 'video' } } : { account_ids: { literal: [] } })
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
