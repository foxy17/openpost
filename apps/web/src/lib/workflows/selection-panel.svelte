<!-- What can be done to several steps at once. -->
<script lang="ts">
	import { stringify } from 'safe-stable-stringify';
	import { Button } from '@openpost/ui/components/button';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { formatCount } from '#lib/format-number.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { aiTextOptions } from './ai-options';
	import type { Step, Value } from './api';
	import Field from './field.svelte';
	import SidePanel from './side-panel.svelte';

	let {
		steps,
		wrappable,
		readonly,
		onchange,
		onwrap,
		onclose
	}: {
		steps: Step[];
		wrappable: boolean;
		readonly: boolean;
		/** Gives one setting to every selected AI step. */
		onchange: (ids: string[], key: string, value: Value) => void;
		onwrap: () => void;
		onclose: () => void;
	} = $props();
	const ai = $derived(steps.filter((step) => step.kind === 'ai_text'));

	function shared(key: string) {
		const [first, ...others] = ai.map((step) => step.inputs?.[key]);
		return others.every((value) => stringify(value) === stringify(first))
			? { value: first }
			: { placeholder: m.common_mixed() };
	}
</script>

<SidePanel title={m.common_selected({ count: formatCount(steps.length) })} {onclose}>
	<fieldset disabled={readonly} class="min-w-0 space-y-5">
		{#if ai.length}
			<p class="text-sm font-medium">
				{m.workflows_edit_ai_steps({ count: formatCount(ai.length) })}
			</p>
			<div class="grid grid-cols-2 items-start gap-x-3 gap-y-5">
				{#each aiTextOptions() as option (option.key)}<Field
						id={`workflow-shared-${option.key}`}
						{...option}
						{...shared(option.key)}
						{readonly}
						onchange={(value) =>
							onchange(
								ai.map((step) => step.id),
								option.key,
								value
							)}
					/>{/each}
			</div>
		{/if}
		<div class={['space-y-2', ai.length && 'border-t pt-5']}>
			<Button variant="outline" disabled={!wrappable} onclick={onwrap}
				><ThemeIcon role="repeat" class="size-4" />{m.workflows_repeat_wrap()}</Button
			>
			{#if !wrappable}<p class="text-xs text-muted-foreground">
					{m.workflows_repeat_wrap_help()}
				</p>{/if}
		</div>
	</fieldset>
</SidePanel>
