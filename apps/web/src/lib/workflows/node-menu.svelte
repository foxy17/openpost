<!-- The right-click menu and the shortcuts every card on the canvas shares. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import * as ContextMenu from '@openpost/ui/components/context-menu';
	import { m } from '#lib/paraglide/messages.js';
	import { addLabel, type CanvasNodeData } from './canvas-node';

	let {
		info,
		onopen,
		children
	}: {
		info: CanvasNodeData;
		onopen: (event: MouseEvent) => void;
		children: Snippet<[(event: KeyboardEvent & { currentTarget: HTMLElement }) => void]>;
	} = $props();

	function keys(event: KeyboardEvent & { currentTarget: HTMLElement }) {
		if (event.isComposing || event.altKey) return;
		if (!info.readonly && (event.key === 'Delete' || event.key === 'Backspace')) {
			if (info.onremove) {
				event.preventDefault();
				info.onremove();
			}
			return;
		}
		if (!info.readonly && (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'd') {
			if (info.onduplicate) {
				event.preventDefault();
				info.onduplicate();
			}
			return;
		}
		if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
			event.preventDefault();
			const bounds = event.currentTarget.getBoundingClientRect();
			event.currentTarget.dispatchEvent(
				new MouseEvent('contextmenu', {
					bubbles: true,
					cancelable: true,
					clientX: bounds.left + 24,
					clientY: bounds.top + 24
				})
			);
		}
	}
</script>

<ContextMenu.Root>
	<ContextMenu.Trigger>{@render children(keys)}</ContextMenu.Trigger>
	<ContextMenu.Content class="[@media(pointer:coarse)]:[&_[role=menuitem]]:min-h-11">
		<ContextMenu.Item onSelect={() => onopen(new MouseEvent('click'))}
			><ThemeIcon role="edit" class="size-4" />{m.workflows_configure()}</ContextMenu.Item
		>
		{#if info.onadd}{#each info.ports as port (port.id)}
				<ContextMenu.Item onSelect={() => info.onadd?.(port.id)}
					><ThemeIcon role="add" class="size-4" />{addLabel(port.id, port.label)}</ContextMenu.Item
				>
			{/each}{/if}
		{#if info.onduplicate}<ContextMenu.Item onSelect={info.onduplicate}
				><ThemeIcon role="copy" class="size-4" />{m.common_duplicate()}</ContextMenu.Item
			>{/if}
		{#if info.onremove}<ContextMenu.Separator /><ContextMenu.Item
				variant="destructive"
				onSelect={info.onremove}
				><ThemeIcon role="delete" class="size-4" />{m.common_delete()}</ContextMenu.Item
			>{/if}
	</ContextMenu.Content>
</ContextMenu.Root>
