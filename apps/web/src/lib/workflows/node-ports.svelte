<!-- Where lines enter and leave a card. Dragging from one connects or adds a step. -->
<script lang="ts">
	import { Handle, Position, useUpdateNodeInternals } from '@xyflow/svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { CanvasNodeData, NodePort } from './canvas-node';

	let { id, info }: { id: string; info: CanvasNodeData } = $props();
	const sides = {
		left: Position.Left,
		right: Position.Right,
		top: Position.Top,
		bottom: Position.Bottom
	};
	const style = ({ at }: Pick<NodePort, 'at'>) =>
		`left:${at.x}px;top:${at.y}px;right:auto;bottom:auto;transform:translate(-50%,-50%)`;
	const update = useUpdateNodeInternals();
	$effect(() => {
		void info.enters;
		void info.ports;
		update(id);
	});
</script>

{#if !info.source}<Handle
		type="target"
		aria-label={m.workflows_port_input({ node: info.label })}
		position={sides[info.enters.side]}
		isConnectable={!info.readonly}
		style={style(info.enters)}
		class="!size-3 !border-2 !border-background !bg-muted-foreground opacity-0 hover:opacity-100 focus-visible:opacity-100"
	/>{/if}
{#each info.ports as port (port.id)}<Handle
		id={port.id}
		type="source"
		aria-label={port.label
			? m.workflows_port_branch_output({ node: info.label, branch: port.label })
			: m.workflows_port_output({ node: info.label })}
		position={sides[port.side]}
		isConnectable={!info.readonly}
		style={style(port)}
		class="!size-2.5 !border-2 !border-background !bg-muted-foreground"
	/>{/each}
