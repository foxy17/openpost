<!-- Which AI model writes the replies: the inherited one, one used lately, or any other name. -->
<script lang="ts">
	import { Input } from '@openpost/ui/components/input';
	import FormField from '#lib/components/form-field.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import Choice from '#lib/workflows/choice.svelte';

	let {
		value = $bindable(),
		inherited,
		recent,
		disabled = false
	}: {
		value: string;
		/** The model an empty value stands for. */
		inherited: string;
		recent: string[];
		disabled?: boolean;
	} = $props();

	const OTHER = 'other:';
	const uid = $props.id();
	let typing = $state(false);
	const known = $derived([...new Set([...(value && !typing ? [value] : []), ...recent])]);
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

<FormField id="{uid}-model" label={m.image_ai_model()}>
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
