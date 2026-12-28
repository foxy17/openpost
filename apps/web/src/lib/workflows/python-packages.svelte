<!-- Chooses which installed packages a Python step can import. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { workflowPythonQueryOptions } from '@openpost/query-catalog';
	import { Checkbox } from '@openpost/ui/components/checkbox';
	import { Label } from '@openpost/ui/components/label';
	import { m } from '#lib/paraglide/messages.js';
	import { workflowQueryAPI } from '#lib/query/workflows.ts';
	import type { Step, Value } from './api';
	import { MAX_PYTHON_PACKAGES, pythonPackages } from './python';

	let {
		workspaceID,
		step,
		readonly = false,
		onchange
	}: {
		workspaceID: string;
		step: Step;
		readonly?: boolean;
		onchange: (inputs: Record<string, Value>) => void;
	} = $props();
	const uid = $props.id();
	const python = createQuery(() => workflowPythonQueryOptions(workflowQueryAPI, workspaceID));
	const chosen = $derived(pythonPackages(step));
	const installed = $derived((python.data?.packages ?? []).filter((item) => item.active));
	// A chosen package stays listed after it is removed, so it can be cleared.
	const options = $derived([
		...installed.map(({ name, version }) => ({ name, version })),
		...chosen
			.filter((name) => !installed.some((item) => item.name === name))
			.map((name) => ({ name, version: '' }))
	]);
	function toggle(name: string) {
		const literal = chosen.includes(name)
			? chosen.filter((item) => item !== name)
			: [...chosen, name];
		onchange({ packages: { literal } });
	}
</script>

{#if python.data}
	<fieldset class="min-w-0 space-y-2">
		<legend class="mb-2 text-sm font-medium">{m.workflows_python_packages()}</legend>
		{#each options as { name, version } (name)}
			<div class="flex items-center gap-2">
				<Checkbox
					id={`${uid}-${name}`}
					checked={chosen.includes(name)}
					disabled={readonly || (!chosen.includes(name) && chosen.length >= MAX_PYTHON_PACKAGES)}
					onCheckedChange={() => toggle(name)}
				/>
				<Label for={`${uid}-${name}`} class="min-w-0 font-normal">
					<bdi class="wrap-anywhere">{name}</bdi>
					<span class={version ? 'text-muted-foreground' : 'text-destructive'}>
						{version || m.workflows_python_not_installed()}
					</span>
				</Label>
			</div>
		{:else}
			<p class="text-xs text-muted-foreground">{m.workflows_python_no_packages()}</p>
		{/each}
	</fieldset>
{/if}
