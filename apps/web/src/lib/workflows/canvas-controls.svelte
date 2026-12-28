<script lang="ts">
	import { MiniMap, Panel, useSvelteFlow, useViewport } from '@xyflow/svelte';
	import { Button } from '@openpost/ui/components/button';
	import { ProtectedIcon, ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { getLocaleTag } from '#lib/i18n.ts';
	import { m } from '#lib/paraglide/messages.js';
	import type { Box } from './canvas-map';

	let { bounds, width, height }: { bounds: Box; width: number; height: number } = $props();
	const flow = useSvelteFlow();
	const viewport = useViewport();
	const zoom = $derived(viewport.current.zoom);
	/** A narrow canvas has no room for an overview on top of it. */
	const larger = $derived(
		width >= 900 && (bounds.width * zoom > width || bounds.height * zoom > height - 60)
	);
	const percent = $derived(
		new Intl.NumberFormat(getLocaleTag(), { style: 'percent' }).format(zoom)
	);
</script>

<!-- On phones the run bar takes the bottom edge, so zoom sits above it. -->
<Panel position="bottom-left" class="max-sm:mb-20!">
	<div
		class="inline-flex items-center gap-0.5 rounded-lg border bg-card/95 p-0.5 shadow-xs backdrop-blur-sm"
		role="group"
		aria-label={m.common_zoom()}
	>
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			class="size-7 [@media(pointer:coarse)]:size-11"
			aria-label={m.common_zoom_out()}
			onclick={() => void flow.zoomOut()}
		>
			<ThemeIcon role="remove" class="size-3.5" />
		</Button>
		<span class="w-10 text-center text-xs text-muted-foreground tabular-nums max-sm:hidden"
			>{percent}</span
		>
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			class="size-7 [@media(pointer:coarse)]:size-11"
			aria-label={m.common_zoom_in()}
			onclick={() => void flow.zoomIn()}
		>
			<ThemeIcon role="add" class="size-3.5" />
		</Button>
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			class="size-7 [@media(pointer:coarse)]:size-11"
			aria-label={m.image_editor_fit_canvas()}
			onclick={() => void flow.fitView({ padding: 0.08, maxZoom: 1 })}
		>
			<ProtectedIcon icon="editor-zoom-fit" class="size-3.5" />
		</Button>
	</div>
</Panel>
{#if larger}<MiniMap
		position="bottom-right"
		class="mb-18! overflow-hidden rounded-lg border max-sm:hidden"
		width={150}
		height={84}
		pannable
		zoomable
		nodeColor={(node) =>
			node.type === 'step'
				? 'var(--muted-foreground)'
				: 'color-mix(in oklab, var(--chart-4) 20%, transparent)'}
		nodeBorderRadius={12}
		maskColor="color-mix(in oklab, var(--background) 60%, transparent)"
		maskStrokeColor="var(--ring)"
		maskStrokeWidth={2}
		ariaLabel={m.workflows_overview()}
	/>{/if}
