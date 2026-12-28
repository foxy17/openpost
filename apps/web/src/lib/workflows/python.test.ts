import { describe, expect, it } from 'vitest';
import type { PythonStatus } from '@openpost/query-catalog';
import type { Definition } from './api';
import { availableReferences, newStep } from './catalog';
import { duplicateStep } from './operations';
import { pythonPackages } from './python';
import { workflowReadiness } from './readiness';
import { workflowSentence } from './sentence';
import { workflowIssues } from './validation';

function definition(code?: string, packages: string[] = []): Definition {
	const step = newStep('python');
	if (code) step.inputs!.code = { literal: code };
	step.inputs!.packages = { literal: packages };
	return { schema: 1, source: { kind: 'manual' }, steps: [step] };
}

describe('python step', () => {
	it('starts valid and offers its result and logs to later steps', () => {
		const start = definition();
		expect(workflowIssues(start)).toEqual([]);
		const later = newStep('text');
		const steps = [...start.steps!, later];
		const names = availableReferences(steps, later.id).map((item) => item.value);
		expect(names).toContain(`${steps[0].id}.data`);
		expect(names).toContain(`${steps[0].id}.logs`);
		expect(workflowSentence(start)).toContain('run a Python script');
	});

	it('leaves braces in code alone, also in a copy', () => {
		const code = 'def run(input):\n    return {"a": {"b": "{{source.title}}"}}';
		const start = definition(code);
		expect(workflowIssues(start)).toEqual([]);
		expect(duplicateStep(start.steps![0]).inputs!.code.literal).toBe(code);
	});

	it('is refused where a router is unsure', () => {
		const router = newStep('ai_router');
		const fallback = newStep('python');
		router.fallback = 'fallback_branch';
		router.fallback_steps = [fallback];
		const found = workflowIssues({ schema: 1, source: { kind: 'manual' }, steps: [router] });
		expect(found.map((issue) => issue.node)).toContain(fallback.id);
	});

	it('says when the server or a package is missing', () => {
		const python: PythonStatus = {
			available: true,
			packages: [{ name: 'ytscrape', version: '2.2.0', active: true, needs: [], created_at: '' }]
		};
		const messages = (packages: string[], status?: PythonStatus) =>
			workflowReadiness(definition(undefined, packages), { python: status }).map(
				(item) => item.message
			);
		expect(messages(['ytscrape'], python)).toEqual([]);
		expect(messages(['requests'], python)).toEqual([
			'The Python package requests is not installed.'
		]);
		expect(messages([], { ...python, available: false })).toEqual([
			'Python is not set up on this server.'
		]);
		expect(messages(['requests'])).toEqual([]);
	});

	it('reads only a list of names as packages', () => {
		const step = newStep('python');
		step.inputs!.packages = { literal: 'requests' };
		expect(pythonPackages(step)).toEqual([]);
	});
});
