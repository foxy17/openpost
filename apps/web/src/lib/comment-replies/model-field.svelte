<!-- Which AI model writes the replies: the inherited one, one the provider offers, or a typed name. -->
<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { commentReplyModelsQueryOptions } from '@openpost/query-catalog';
	import { Input } from '@openpost/ui/components/input';
	import FormField from '#lib/components/form-field.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { commentReplyAPI } from '#lib/query/comment-replies.ts';
	import Choice from '#lib/workflows/choice.svelte';

	let {
		value = $bindable(),
		workspaceId,
		inherited,
		disabled = false
	}: {
		value: string;
		workspaceId: string;
		/** The model an empty value stands for. */
		inherited: string;
		disabled?: boolean;
	} = $props();

	const OTHER = 'other:';
	const uid = $props.id();
	let typing = $state(false);
	const models = createQuery(() => commentReplyModelsQueryOptions(commentReplyAPI, workspaceId));
	const known = $derived([
		...new Set([...(value && !typing ? [value] : []), ...(models.data ?? [])])
	]);
	const options = $derived([
		{
			value: 'default:',
			label: inherited
				? m.comment_replies_model_default({ model: inherited })
				: m.workflows_ai_server_default()
		},
		...known.map((model) => ({ value: model, label: model })),
		{ value: OTHER, label: m.comment_replies_model_other() }
	]);

	function choose(next: string) {
		typing = next === OTHER;
		value = typing || next === 'default:' ? '' : next;
	}
</script>

<FormField
	id="{uid}-model"
	label={m.image_ai_model()}
	description={typing ? m.comment_replies_model_help() : undefined}
>
	{#snippet children({ id, describedBy })}
		<Choice
			{id}
			{disabled}
			describedby={describedBy}
			value={typing ? OTHER : value || 'default:'}
			{options}
			onchange={choose}
		/>
		{#if typing}
			<Input
				{disabled}
				bind:value
				maxlength={200}
				autocomplete="off"
				spellcheck={false}
				aria-label={m.comment_replies_model_name()}
				placeholder={m.comment_replies_model_name()}
			/>
		{/if}
	{/snippet}
</FormField>
