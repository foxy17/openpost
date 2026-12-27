<!-- Sits beside the canvas, which stays usable. A phone raises it as a sheet instead. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { Button } from '@openpost/ui/components/button';
	import * as Dialog from '@openpost/ui/components/dialog';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { m } from '#lib/paraglide/messages.js';

	let { title, onclose, children }: { title: string; onclose: () => void; children: Snippet } =
		$props();
	const phone = new MediaQuery('(max-width: 639px)');
</script>

{#if phone.current}
	<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
		<Dialog.Content mobileLayout="sheet" class="overflow-y-auto">
			<Dialog.Title>{title}</Dialog.Title>
			{@render children()}
		</Dialog.Content>
	</Dialog.Root>
{:else}
	<aside class="flex w-[400px] max-w-[50%] shrink-0 flex-col border-s bg-card" aria-label={title}>
		<header class="flex h-13 shrink-0 items-center justify-between gap-2 border-b ps-4 pe-2">
			<h2 class="truncate text-sm font-medium">{title}</h2>
			<Button
				variant="ghost"
				size="icon"
				class="[@media(pointer:coarse)]:size-11"
				aria-label={m.common_close()}
				onclick={onclose}><ThemeIcon role="close" class="size-4" /></Button
			>
		</header>
		<div class="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4">{@render children()}</div>
	</aside>
{/if}
