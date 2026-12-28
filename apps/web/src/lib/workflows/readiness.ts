import { stepLocations } from './operations';
import { z } from 'zod';
import type { SocialAccount } from '#lib/api/client.ts';
import type { PythonStatus } from '@openpost/query-catalog';
import type { Definition, Step } from './api';
import { pythonPackages } from './python';
import { m } from '#lib/paraglide/messages.js';

export const AI_SETUP_URL = 'https://openpo.st/docs/self-hosting/ai';

export type Fix = { label: string; href: string; external?: boolean };
/** A step that validates but cannot succeed until something outside the workflow changes. */
export type Readiness = { node: string; message: string; fix: Fix };

const aiKinds = new Set<Step['kind']>(['build_draft', 'ai_text', 'ai_decision', 'ai_router']);
const destinationKinds = new Set<Step['kind']>(['build_draft', 'create_draft']);

function needsAI(step: Step): boolean {
	return aiKinds.has(step.kind) || (step.kind === 'repeat' && step.repeat?.check === 'ai_decision');
}

function aiFix(): Fix {
	return { label: m.workflows_fix_ai(), href: AI_SETUP_URL, external: true };
}

function accountsFix(): Fix {
	return { label: m.workflows_fix_accounts(), href: '/accounts' };
}

function pythonIssue(step: Step, python: PythonStatus): string {
	if (!python.available) return m.workflows_ready_python();
	const missing = pythonPackages(step).find(
		(name) => !python.packages?.some((item) => item.active && item.name === name)
	);
	return missing ? m.workflows_ready_python_package({ name: missing }) : '';
}

const accountIDs = z.array(z.string()).catch([]);
function literalAccounts(step: Step): string[] {
	const value = step.inputs?.account_ids;
	return value?.reference ? [] : accountIDs.parse(value?.literal);
}

/**
 * Readiness reads the workspace around the workflow: whether this server can
 * write with AI and whether chosen accounts are still connected. `aiAvailable`
 * is undefined until the server answers, which reports nothing.
 */
export function workflowReadiness(
	definition: Definition,
	{
		aiAvailable,
		accounts,
		python
	}: { aiAvailable?: boolean; accounts?: SocialAccount[]; python?: PythonStatus }
): Readiness[] {
	const items: Readiness[] = [];
	const byID = new Map((accounts ?? []).map((account) => [account.id, account]));
	for (const { step } of stepLocations(definition.steps)) {
		if (aiAvailable === false && needsAI(step))
			items.push({
				node: step.id,
				message: m.workflows_ready_ai(),
				fix: aiFix()
			});
		const problem = python && step.kind === 'python' ? pythonIssue(step, python) : '';
		if (problem)
			items.push({
				node: step.id,
				message: problem,
				fix: { label: m.workflows_fix_python(), href: '/settings?tab=instance' }
			});
		if (accounts && destinationKinds.has(step.kind)) {
			const unavailable = literalAccounts(step).filter((id) => byID.get(id)?.is_active !== true);
			if (unavailable.length)
				items.push({
					node: step.id,
					message: m.workflows_ready_accounts(),
					fix: accountsFix()
				});
		}
	}
	return items;
}

/** Server failures are short lowercase sentences; known causes get a way to fix them. */
export type RunErrorDescription = { message: string; fix?: Fix };

export function describeRunError(raw: string): RunErrorDescription {
	const text = raw.trim();
	if (/configure an ai provider|workflow ai is disabled/i.test(text))
		return { message: m.workflows_error_ai(), fix: aiFix() };
	if (/^text is not valid json/i.test(text)) return { message: m.workflows_error_json() };
	if (/workspace access no longer permits/i.test(text))
		return { message: m.workflows_error_access() };
	if (/reconnect|not connected|disconnected|token (?:has )?(?:expired|been revoked)/i.test(text))
		return { message: sentence(text), fix: accountsFix() };
	return { message: sentence(text) };
}

function sentence(text: string): string {
	if (!text) return text;
	const capital = text.charAt(0).toLocaleUpperCase() + text.slice(1);
	return /[.!?…]$/u.test(capital) ? capital : `${capital}.`;
}
