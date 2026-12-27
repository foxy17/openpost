<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Label } from '@openpost/ui/components/label';
	import { m } from '#lib/paraglide/messages.js';
	import Choice from './choice.svelte';
	import type { Step } from './api';
	import type { Reference } from './fields';
	import { firstRoundSteps, MAX_ROUNDS, newRepeat } from './repeat';

	let {
		step,
		references,
		stepName,
		onchange,
		check
	}: {
		step: Step;
		references: Reference[];
		stepName: (id: string) => string;
		onchange: (edit: (target: Step) => void) => void;
		/** The fields of the chosen check. */
		check: Snippet;
	} = $props();
	const settings = $derived(step.repeat ?? newRepeat());
	const starts = $derived(firstRoundSteps(step, references));
	const hasEnding = $derived(Boolean(step.else?.length));
	const asksFirstRound = $derived(
		starts.length > 0 || Object.keys(settings.start ?? {}).length > 0
	);

	function change(edit: (repeat: NonNullable<Step['repeat']>, target: Step) => void) {
		onchange((target) => edit((target.repeat ??= newRepeat()), target));
	}

	function chooseCheck(value: string) {
		if (value !== 'comparison' && value !== 'ai_decision') return;
		change((repeat, target) => {
			repeat.check = value;
			const { feedback } = target.inputs;
			target.inputs =
				value === 'comparison'
					? { left: { literal: '' }, operator: { literal: 'equals' }, right: { literal: '' } }
					: { text: { literal: '' }, instructions: { literal: '' } };
			if (feedback) target.inputs.feedback = feedback;
		});
	}
	function chooseEnding(value: string) {
		if (value === 'continue' || value === 'stop' || value === 'steps')
			change((repeat) => (repeat.on_exhausted = value));
	}
	function chooseStart(id: string, start: string) {
		change((repeat) => {
			const { [id]: _previous, ...others } = repeat.start ?? {};
			repeat.start = start === '-' ? others : { ...others, [id]: start };
		});
	}
</script>

<div class="space-y-5">
	<div class="grid gap-4 sm:grid-cols-2">
		<div class="space-y-2">
			<Label for="repeat-rounds">{m.workflows_repeat_rounds()}</Label>
			<Choice
				id="repeat-rounds"
				value={String(settings.max_rounds)}
				options={Array.from({ length: MAX_ROUNDS }, (_, i) => ({
					value: String(i + 1),
					label: String(i + 1)
				}))}
				onchange={(value) => change((repeat) => (repeat.max_rounds = Number(value)))}
			/>
		</div>
		<div class="space-y-2">
			<Label for="repeat-check">{m.workflows_repeat_check()}</Label>
			<Choice
				id="repeat-check"
				value={settings.check}
				options={[
					{ value: 'comparison', label: m.workflows_operator() },
					{ value: 'ai_decision', label: m.workflows_ai_decision() }
				]}
				onchange={chooseCheck}
			/>
		</div>
	</div>
	{@render check()}
	<div class="space-y-2">
		<Label for="repeat-ending">{m.workflows_repeat_exhausted()}</Label>
		<Choice
			id="repeat-ending"
			disabled={hasEnding}
			value={settings.on_exhausted}
			options={[
				{ value: 'continue', label: m.workflows_repeat_continue() },
				{ value: 'stop', label: m.workflows_repeat_stop() },
				{ value: 'steps', label: m.workflows_repeat_steps() }
			]}
			onchange={chooseEnding}
		/>
		{#if settings.on_exhausted === 'steps'}<p class="text-xs text-muted-foreground">
				{hasEnding ? m.workflows_route_has_steps() : m.workflows_route_fallback_empty()}
			</p>{/if}
	</div>
	{#if step.then?.length && asksFirstRound}
		<fieldset class="space-y-3 border-t pt-4">
			<legend class="sr-only">{m.workflows_repeat_first()}</legend>
			<div>
				<p class="text-sm font-medium" aria-hidden="true">{m.workflows_repeat_first()}</p>
				<p class="mt-1 text-xs leading-5 text-muted-foreground">
					{m.workflows_repeat_first_help()}
				</p>
			</div>
			{#each step.then as child (child.id)}
				<div class="grid items-center gap-2 sm:grid-cols-2">
					<Label for={`repeat-start-${child.id}`} class="min-w-0 truncate"
						>{stepName(child.id)}</Label
					>
					<Choice
						id={`repeat-start-${child.id}`}
						value={settings.start?.[child.id] ?? '-'}
						options={[
							{ value: '-', label: m.common_none() },
							...starts.map((id) => ({ value: id, label: stepName(id) }))
						]}
						onchange={(start) => chooseStart(child.id, start)}
					/>
				</div>
			{/each}
		</fieldset>
	{/if}
</div>
