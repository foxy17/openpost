<!-- Says that a path stops here. -->
<script lang="ts">
	import { Handle, Position, type Node, type NodeProps } from '@xyflow/svelte';

	let { data }: NodeProps<Node<{ label: string; width: number; height: number }>> = $props();
</script>

<Handle type="target" position={Position.Left} isConnectable={false} class="!opacity-0" />
<span
	class="flex items-center justify-center rounded-md border border-dashed bg-background text-xs whitespace-nowrap text-muted-foreground"
	style:width={`${data.width}px`}
	style:height={`${data.height}px`}>{data.label}</span
>
