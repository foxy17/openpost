import { browser } from '$app/env';
import { z } from 'zod';

const offsetsSchema = z.record(
	z.string(),
	z.object({ x: z.number().finite(), y: z.number().finite() })
);
const foldsSchema = z.record(z.string(), z.boolean());

/** How far each step was moved from its place in the layout. */
export type CanvasOffsets = z.infer<typeof offsetsSchema>;
/** Which blocks and rows of web requests were opened or folded. */
export type CanvasFolds = z.infer<typeof foldsSchema>;

/** Something about one workflow's canvas that only this browser remembers. */
function canvasStore<T extends object>(name: string, schema: z.ZodType<T>, empty: T) {
	const key = (workspaceID: string, workflowID: string) =>
		`openpost-workflow-${name}:${JSON.stringify([workspaceID, workflowID])}`;
	return {
		read(workspaceID: string, workflowID: string): T {
			if (!browser || !workspaceID || !workflowID) return empty;
			try {
				const value = localStorage.getItem(key(workspaceID, workflowID));
				if (!value) return empty;
				const parsed = schema.safeParse(JSON.parse(value));
				return parsed.success ? parsed.data : empty;
			} catch {
				return empty;
			}
		},
		write(workspaceID: string, workflowID: string, value: T): boolean {
			if (!browser || !workspaceID || !workflowID) return false;
			try {
				localStorage.setItem(key(workspaceID, workflowID), JSON.stringify(value));
				return true;
			} catch {
				// A blocked browser store must not prevent editing or local undo.
				return false;
			}
		}
	};
}

export const canvasOffsets = canvasStore('canvas-v2', offsetsSchema, {});
export const canvasFolds = canvasStore('folds', foldsSchema, {});

const PANES_KEY = 'openpost-workflow-step-panes';
const panesSchema = z.object({
	input: z.number().min(0.1).max(0.85),
	output: z.number().min(0.1).max(0.85),
	/** A trigger has no input, so its test data gets more room. */
	trigger: z.number().min(0.1).max(0.85)
});
/** How much of the step workspace each side takes, as a fraction of its width. */
export type StepPanes = z.infer<typeof panesSchema>;
export const DEFAULT_PANES: StepPanes = { input: 0.29, output: 0.31, trigger: 0.5 };

export function readStepPanes(): StepPanes {
	if (!browser) return DEFAULT_PANES;
	try {
		return panesSchema.parse(JSON.parse(localStorage.getItem(PANES_KEY) ?? ''));
	} catch {
		return DEFAULT_PANES;
	}
}

export function writeStepPanes(panes: StepPanes): void {
	if (!browser) return;
	try {
		localStorage.setItem(PANES_KEY, JSON.stringify(panes));
	} catch {
		// A blocked browser store only loses the widths.
	}
}
