import { z } from 'zod';
import type { Step } from './api';

export const MAX_PYTHON_PACKAGES = 5;

const names = z.array(z.string()).catch([]);
/** The packages a Python step imports. */
export function pythonPackages(step: Step): string[] {
	return names.parse(step.inputs?.packages?.literal);
}
