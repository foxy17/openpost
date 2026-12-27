import type { Definition, Run, Step, WorkflowData } from './api';
import { stepLocations } from './operations';
import { roundData } from './repeat';
import { repeatRounds, resultsAt, type Round } from './run-facts';

type StepResult = NonNullable<Run['steps']>[number];

export type RunView = {
	/** The rounds of each block so far. */
	rounds: ReadonlyMap<string, Round[]>;
	/** The round on screen for each block. */
	shown: Readonly<Record<string, number>>;
	/** One result for each step the run reached. */
	results: ReadonlyMap<string, StepResult>;
};

/** What a run looks like on screen: the chosen round of each block, or its last one. */
export function runView(
	definition: Definition,
	run: Pick<Run, 'steps'> | undefined,
	chosen: Readonly<Record<string, number>>
): RunView {
	const blocks = new Map<string, string>();
	const rounds = new Map<string, Round[]>();
	for (const { step } of stepLocations(definition.steps)) {
		if (step.kind !== 'repeat') continue;
		for (const { step: child } of stepLocations(step.then)) blocks.set(child.id, step.id);
		if (run) rounds.set(step.id, repeatRounds(run, step.id));
	}
	const shown = Object.fromEntries(
		[...rounds].map(([id, all]) => [id, chosen[id] ?? all.at(-1)?.round ?? 0])
	);
	const results = resultsAt(run?.steps, shown, (id) => blocks.get(id));
	return { rounds, shown, results: new Map(results.map((result) => [result.step_id, result])) };
}

/** What the steps of a block could read from it in one round of a run. */
export function recordedRound(
	repeat: Step,
	run: Pick<Run, 'steps'>,
	round: number,
	data: WorkflowData
) {
	if (round < 2) return roundData(repeat, data);
	const last = repeatRounds(run, repeat.id).find((item) => item.round === round - 1);
	return {
		round,
		feedback: last?.feedback ?? '',
		previous: Object.fromEntries(
			(run.steps ?? [])
				.filter((result) => result.round === round - 1 && result.state === 'succeeded')
				.map((result) => [result.step_id, result.output])
		)
	};
}
