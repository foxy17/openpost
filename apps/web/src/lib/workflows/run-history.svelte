<!-- The runs of one workflow, newest first. A phone gets a picker instead of the list. -->
<script lang="ts">
	import type { WorkflowRunSummary } from '@openpost/query-catalog';
	import { formatDateTime } from '#lib/relative-time.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { costAmount } from './ai-cost';
	import { runModeLabel, runStateLabel } from './catalog';
	import Choice from './choice.svelte';
	import { describeRunError } from './readiness';
	import { runDuration, runFinished, roundsUsed } from './run-facts';
	import RunMark from './run-mark.svelte';

	let {
		runs,
		selected,
		onselect
	}: {
		runs: WorkflowRunSummary[];
		selected: string;
		onselect: (id: string) => void;
	} = $props();

	function facts(run: WorkflowRunSummary): string {
		const rounds = roundsUsed(run);
		return [
			run.mode === 'live' ? '' : runModeLabel(run.mode),
			runFinished(run.state) ? runDuration(run) : '',
			rounds ? m.workflows_rounds_used({ count: rounds }) : '',
			costAmount(run.ai_cost)
		]
			.filter(Boolean)
			.join(' · ');
	}
</script>

<div class="border-b bg-card p-2 md:hidden">
	<Choice
		label={m.workflows_runs()}
		value={selected}
		options={runs.map((run) => ({
			value: run.id,
			label: [runStateLabel(run.state), formatDateTime(run.created_at), facts(run)]
				.filter(Boolean)
				.join(' · ')
		}))}
		onchange={onselect}
	/>
</div>
<ul class="hidden divide-y md:block">
	{#each runs as run (run.id)}<li class="py-1">
			<button
				type="button"
				class={[
					'w-full rounded-lg px-3 py-2.5 text-start hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring',
					selected === run.id && 'bg-accent'
				]}
				aria-pressed={selected === run.id}
				onclick={() => onselect(run.id)}
			>
				<span class="flex items-center gap-2 text-sm font-medium"
					><RunMark state={run.state} />{runStateLabel(run.state)}</span
				>
				<span class="mt-1 block text-xs text-muted-foreground"
					>{formatDateTime(run.created_at)}</span
				>
				{#if facts(run)}<span class="mt-0.5 block text-xs text-muted-foreground tabular-nums"
						>{facts(run)}</span
					>{/if}
				{#if run.state === 'failed' && run.error}<span
						class="mt-1 line-clamp-2 block text-xs text-destructive"
						>{describeRunError(run.error).message}</span
					>{/if}
			</button>
		</li>{/each}
</ul>
