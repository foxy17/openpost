import type { WorkflowAICall, WorkflowAICost } from '@openpost/query-catalog';
import { addAICalls } from '@openpost/query-catalog';
import { formatCount, formatSmallMoney } from '#lib/format-number.ts';
import { m } from '#lib/paraglide/messages.js';
import type { Run } from './api';
import { formatDuration } from './run-facts';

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

/** The calls this run paid for in one result. A block without a round has the checks of all. */
function stepCalls(run: Pick<Run, 'ai_calls'>, step: StepResult): WorkflowAICall[] {
	return (run.ai_calls ?? []).filter(
		(call) =>
			call.step_id === step.step_id &&
			((step.kind === 'repeat' && !step.round) || (call.round ?? 0) === (step.round ?? 0))
	);
}

/** What one round of a block cost, its check included. */
export function roundCost(
	run: Pick<Run, 'ai_calls'>,
	round: number,
	inBlock: (id: string) => boolean
): string {
	return costSummary(
		addAICalls((run.ai_calls ?? []).filter((call) => call.round === round && inBlock(call.step_id)))
	);
}

/** What one result used. A result kept from an earlier run was paid for there. */
function usage(run: Pick<Run, 'ai_calls'>, step: StepResult) {
	const calls = stepCalls(run, step);
	const carried = !calls.length && run.ai_calls && step.output?.usage;
	return {
		model: calls[0]?.model ?? '',
		tokens: calls.reduce((sum, call) => sum + call.input_tokens + call.output_tokens, 0),
		cost: step.reused
			? m.workflows_cost_reused()
			: carried
				? m.workflows_cost_carried()
				: costSummary(addAICalls(calls))
	};
}

export function stepUsage(run: Pick<Run, 'ai_calls'>, step: StepResult): string {
	const { model, tokens, cost } = usage(run, step);
	return [model, tokens ? m.workflows_usage_tokens({ count: formatCount(tokens) }) : '', cost]
		.filter(Boolean)
		.join(' · ');
}

/** The same facts one by one, with how long the step took. */
export function stepFacts(run: Pick<Run, 'ai_calls'>, step: StepResult) {
	const { model, tokens, cost } = usage(run, step);
	return [
		{ label: m.common_duration(), value: formatDuration(step) },
		{ label: m.image_ai_model(), value: model },
		{ label: m.workflows_tokens(), value: tokens ? formatCount(tokens) : '' },
		{ label: m.workflows_cost(), value: cost }
	].filter(({ value }) => value);
}
