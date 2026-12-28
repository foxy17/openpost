<script lang="ts">
	import SettingSwitch from '#lib/components/setting-switch.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { Step, WorkflowData } from './api';
	import Field from './field.svelte';
	import { comparisonFields, type Reference } from './fields';

	/** Lets a repeated step keep its last result until a comparison asks for a new one. */
	let {
		step,
		references,
		data,
		readonly = false,
		onchange
	}: {
		step: Step;
		references: Reference[];
		data: WorkflowData;
		readonly?: boolean;
		onchange: (edit: (target: Step) => void) => void;
	} = $props();

	function toggle(on: boolean) {
		onchange((target) => {
			if (on)
				target.redo_when = {
					left: { literal: '' },
					operator: { literal: 'equals' },
					right: { literal: '' }
				};
			else delete target.redo_when;
		});
	}
</script>

<div class="space-y-4 border-t pt-4">
	<SettingSwitch
		id="workflow-redo"
		label={m.workflows_repeat_redo()}
		description={m.workflows_repeat_redo_help()}
		checked={Boolean(step.redo_when)}
		disabled={readonly}
		onCheckedChange={toggle}
	/>
	{#if step.redo_when}
		{#each comparisonFields() as field (field.key)}<Field
				{readonly}
				{data}
				{references}
				{...field}
				id={`workflow-redo-${field.key}`}
				value={step.redo_when[field.key]}
				onchange={(value) =>
					onchange((target) => (target.redo_when = { ...target.redo_when, [field.key]: value }))}
			/>{/each}
	{/if}
</div>
