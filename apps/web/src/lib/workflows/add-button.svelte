<script lang="ts">
	import type { ClassValue } from 'svelte/elements';
	import { Tip } from '@openpost/ui/components/tooltip';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { addLabel } from './canvas-node';
	import type { Port } from './graph';

	let {
		port,
		route,
		onadd,
		class: className,
		style
	}: {
		port: Port;
		/** The path the step goes on, when it has a name. */
		route?: string;
		onadd: (port: Port) => void;
		class?: ClassValue;
		style?: string;
	} = $props();
	const label = $derived(addLabel(port, route));
</script>

<Tip {label}>
	{#snippet trigger(tipProps)}
		<button
			{...tipProps}
			type="button"
			class={[
				'nodrag nopan flex size-6 items-center justify-center rounded-full border bg-card text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring [@media(pointer:coarse)]:size-11',
				className
			]}
			{style}
			aria-label={label}
			onclick={() => onadd(port)}><ThemeIcon role="add" class="size-3.5" /></button
		>
	{/snippet}
</Tip>
