<script lang="ts">
	import type { ClassValue } from 'svelte/elements';
	import { Button } from '@openpost/ui/components/button';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { m } from '#lib/paraglide/messages.js';

	let {
		folded,
		label,
		onfold,
		class: className
	}: { folded: boolean; label: string; onfold: () => void; class?: ClassValue } = $props();
</script>

<Button
	variant="ghost"
	size="icon-sm"
	class={['nodrag nopan size-6 [@media(pointer:coarse)]:size-11', className]}
	aria-expanded={!folded}
	aria-label={m.workflows_show_steps({ step: label })}
	onclick={onfold}
	><ThemeIcon role={folded ? 'chevron-right' : 'chevron-down'} class="size-4" /></Button
>
