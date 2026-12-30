<script lang="ts">
	import type { WorkflowData, Step, Value, Connection } from './api';
	import { stepFields, type Reference } from './fields';
	import Field from './field.svelte';
	import Choice from './choice.svelte';
	import CurlImport from './curl-import.svelte';
	import PythonPackages from './python-packages.svelte';
	import { resolveAppPath } from '#lib/app-path.ts';
	import { Label } from '@openpost/ui/components/label';
	import Destinations from './destinations.svelte';
	import type { SocialAccount } from '@openpost/query-catalog';
	import { m } from '#lib/paraglide/messages.js';
	let {
		step,
		workspaceID,
		references,
		accounts,
		connections = [],
		oninputs,
		readonly = false,
		data = {}
	}: {
		step: Step;
		workspaceID: string;
		readonly?: boolean;
		data?: WorkflowData;
		oninputs: (inputs: Record<string, Value>) => void;
		accounts: SocialAccount[];
		references: Reference[];
		connections?: Connection[];
	} = $props();
	const limit = $derived(step.inputs?.delete_after_days);
	const deletesIdeas = $derived(
		step.kind === 'save_idea' && Boolean(limit?.literal || limit?.reference)
	);
</script>

<div class="space-y-5">
	{#if step.kind === 'merge'}
		<p class="text-xs leading-5 text-muted-foreground">
			{m.workflows_merge_help()}
		</p>
	{/if}
	{#if deletesIdeas}
		<p class="text-xs leading-5 text-muted-foreground">
			{m.workflows_save_idea_delete_after_help()}
		</p>
	{/if}
	{#if step.kind === 'http_request'}
		<CurlImport onimport={oninputs} />
		<div class="space-y-2">
			<Label for="request-connection">{m.workflows_connection()}</Label><Choice
				id="request-connection"
				value={String(step.inputs?.connection_id?.literal || 'none')}
				label={m.workflows_connection()}
				options={[
					{ value: 'none', label: m.workflows_no_auth() },
					...connections
						.filter((connection) => connection.kind !== 'github')
						.map((connection) => ({ value: connection.id, label: connection.name }))
				]}
				onchange={(id) => oninputs({ connection_id: { literal: id === 'none' ? '' : id } })}
			/><a href="/workflows/connections" class="text-xs underline underline-offset-4">
				{m.workflows_manage_connections()}
			</a>
		</div>
		<p class="text-xs leading-5 text-muted-foreground">{m.workflows_safe_request()}</p>
	{/if}
	<div class="grid grid-cols-2 items-start gap-x-3 gap-y-5">
		{#each stepFields(step.kind, step.inputs, step.repeat) as field (field.key)}
			<div class={['min-w-0', !field.half && 'col-span-full']}>
				<Field
					{readonly}
					{data}
					id={`workflow-${field.key}`}
					{...field}
					value={step.inputs?.[field.key]}
					references={field.code || field.authored ? [] : references}
					onchange={(value) => oninputs({ [field.key]: value })}
				/>
			</div>
		{/each}
	</div>
	{#if step.kind === 'code'}
		<p class="text-xs leading-5 text-muted-foreground">
			{m.workflows_code_hint()}
		</p>
	{/if}
	{#if step.kind === 'python'}
		<p class="text-xs leading-5 text-muted-foreground">
			{m.workflows_python_hint()}
		</p>
		<PythonPackages {workspaceID} {step} {readonly} onchange={oninputs} />
	{/if}
	{#if step.kind === 'create_draft' && step.inputs?.source_publication_id}
		<div class="space-y-2 text-sm">
			<a
				class="underline underline-offset-4"
				href={resolveAppPath(
					'/publications/' + encodeURIComponent(String(step.inputs.source_publication_id.literal))
				)}
			>
				{m.common_open_post()}
			</a>
			<p>
				{m.workflows_post_revision_label({
					revision: Number(step.inputs.source_revision?.literal)
				})}
			</p>
			<p class="text-muted-foreground">{m.repeat_post_source()}</p>
		</div>
	{:else if step.kind === 'create_draft' || step.kind === 'build_draft'}
		<Destinations
			{workspaceID}
			{accounts}
			inputs={step.inputs ?? {}}
			{readonly}
			onchange={oninputs}
		/>
	{/if}
</div>
