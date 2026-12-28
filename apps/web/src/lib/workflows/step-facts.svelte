<!-- How long a step took in a run and what it used. -->
<script lang="ts">
	import { resolveAppPath } from '#lib/app-path.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { Button } from '@openpost/ui/components/button';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { stepFacts } from './ai-cost';
	import type { Run } from './api';
	import { findStep } from './catalog';
	import RouterResult from './router-result.svelte';
	import { savedLink } from './save-idea';

	let {
		run,
		result,
		onretry
	}: {
		run: Run;
		result: NonNullable<Run['steps']>[number];
		onretry?: () => void;
	} = $props();
	const link = $derived(savedLink(result));
	const logs = $derived(result.kind === 'python' ? String(result.output?.logs ?? '') : '');
</script>

<div class="space-y-3 border-b px-4 py-3">
	<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-xs">
		{#each stepFacts(run, result) as { label, value } (label)}
			<dt class="text-muted-foreground">{label}</dt>
			<dd class="min-w-0 truncate tabular-nums">{value}</dd>
		{/each}
	</dl>
	{#if result.kind === 'ai_router' && result.state === 'succeeded'}
		<RouterResult step={findStep(run.definition.steps, result.step_id)} output={result.output} />
	{/if}
	{#if logs}
		<div>
			<p class="text-xs text-muted-foreground">{m.workflows_python_logs()}</p>
			<pre
				class="mt-1 max-h-40 overflow-auto rounded-md bg-muted/50 p-2 text-xs whitespace-pre-wrap"
				dir="ltr"
				>{logs}</pre>
		</div>
	{/if}
	{#if link || onretry}
		<div class="flex flex-wrap gap-2">
			{#if link}
				<Button size="sm" variant="outline" href={resolveAppPath(link)}>
					{result.kind === 'save_idea' ? m.video_editor_export_open() : m.workflows_edit()}
				</Button>
			{/if}
			{#if onretry}
				<Button size="sm" variant="outline" onclick={onretry}>
					<ThemeIcon role="refresh" class="size-4" />{m.workflows_retry_from_here()}
				</Button>
			{/if}
		</div>
	{/if}
</div>
