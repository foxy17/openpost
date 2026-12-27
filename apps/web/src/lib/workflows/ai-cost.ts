import type { WorkflowAICall, WorkflowAICost } from '@openpost/query-catalog';
import { addAICalls } from '@openpost/query-catalog';
import { formatCount, formatSmallMoney } from '#lib/format-number.ts';
import { m } from '#lib/paraglide/messages.js';
import type { Run } from './api';

type StepResult = NonNullable<Run['steps']>[number];

/** "$0.0312 est.", or nothing when no call has a known cost. */
export function costAmount(cost: WorkflowAICost | undefined): string {
	if (!cost || cost.calls === cost.unpriced) return '';
	const amount = formatSmallMoney(cost.cost_usd);
	return cost.estimated ? m.workflows_cost_estimated({ amount }) : amount;
}

/** The amount, and how many calls it leaves out because they have no price. */
export function costSummary(cost: WorkflowAICost | undefined): string {
	const missing = cost?.unpriced
		? m.workflows_cost_unpriced({ count: formatCount(cost.unpriced) })
		: '';
	return [costAmount(cost), missing].filter(Boolean).join(' · ');
}

/** The calls this run paid for in one step, or in one round of it. */
export function stepCalls(
	run: Pick<Run, 'ai_calls'>,
	id: string,
	round?: number
): WorkflowAICall[] {
	return (run.ai_calls ?? []).filter(
		(call) => call.step_id === id && (call.round ?? 0) === (round ?? 0)
	);
}

/** What one result used. A result kept from an earlier run was paid for there. */
export function stepUsage(run: Pick<Run, 'ai_calls'>, step: StepResult): string {
	const calls = stepCalls(run, step.step_id, step.round);
	if (calls.length) {
		const tokens = calls.reduce((sum, call) => sum + call.input_tokens + call.output_tokens, 0);
		return [
			calls[0].model,
			tokens ? m.workflows_usage_tokens({ count: formatCount(tokens) }) : '',
			costSummary(addAICalls(calls))
		]
			.filter(Boolean)
			.join(' · ');
	}
	return run.ai_calls && step.output?.usage ? m.workflows_cost_carried() : '';
}
