<script module lang="ts">
	import type { WireTone } from './canvas-map';
	import type { Port } from './graph';
	import type { WirePath } from './wire-path';

	export type WireData = {
		path: WirePath;
		tone: WireTone;
		label?: string;
		/** Names the path for someone who adds a step to it. */
		route?: string;
		onadd?: (port: Port) => void;
		port: Port;
	};
</script>

<script lang="ts">
	import { BaseEdge, EdgeLabel, type Edge, type EdgeProps } from '@xyflow/svelte';
	import AddButton from './add-button.svelte';

	let { id, data, markerEnd }: EdgeProps<Edge<WireData>> = $props();
	const path = $derived(data?.path);
	const line = $derived(path?.points.map(({ x, y }, i) => `${i ? 'L' : 'M'}${x} ${y}`).join(''));
	const tones = {
		plain: 'text-muted-foreground',
		passed: 'text-success-foreground',
		exhausted: 'text-warning-foreground',
		again: 'text-foreground'
	};
</script>

{#if data && path && line}
	<BaseEdge
		{id}
		path={line}
		{markerEnd}
		class={['workflow-wire', tones[data.tone]]}
		style={`stroke: ${data.tone === 'plain' ? 'var(--muted-foreground)' : 'currentColor'}; stroke-width: 1.5; stroke-linejoin: round${data.tone === 'again' ? '; stroke-dasharray: 5 4' : ''}`}
	/>
	{#if data.label}<EdgeLabel
			x={path.label.x}
			y={path.label.y}
			class={[
				'pointer-events-none! rounded bg-background! px-1.5 py-0.5 text-xs font-medium whitespace-nowrap',
				path.label.align !== 'center' && `workflow-wire-${path.label.align}`,
				tones[data.tone]
			]}>{data.label}</EdgeLabel
		>{/if}
	{#if data.onadd}<EdgeLabel x={path.button.x} y={path.button.y} transparent
			><AddButton port={data.port} route={data.route} onadd={data.onadd} /></EdgeLabel
		>{/if}
{/if}
