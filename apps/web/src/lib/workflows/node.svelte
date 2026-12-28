<script lang="ts">
	import type { Node, NodeProps } from '@xyflow/svelte';
	import { Button } from '@openpost/ui/components/button';
	import { Tip } from '@openpost/ui/components/tooltip';
	import { ProtectedIcon, ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { m } from '#lib/paraglide/messages.js';
	import AddButton from './add-button.svelte';
	import { runStateLabel } from './catalog';
	import type { CanvasNodeData } from './canvas-node';
	import FoldButton from './fold-button.svelte';
	import { routeHeight, routerHeader } from './graph';
	import NodeIcon from './node-icon.svelte';
	import NodeMenu from './node-menu.svelte';
	import NodePorts from './node-ports.svelte';
	import RunMark from './run-mark.svelte';

	let { id, data: info }: NodeProps<Node<CanvasNodeData>> = $props();
	const caption = $derived(
		info.issues
			? m.common_needs_attention()
			: info.unreached
				? m.workflows_not_reached()
				: info.description
	);
	const next = $derived(info.ports[0]);
</script>

<div class="relative" style:width={`${info.box.width}px`} style:height={`${info.box.height}px`}>
	<NodeMenu {info} onopen={info.onselect}>
		{#snippet children(keys)}
			<button
				type="button"
				onkeydown={keys}
				onclick={info.onselect}
				class={[
					'block h-full w-full overflow-hidden rounded-xl border bg-card text-start text-card-foreground shadow-xs hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring',
					info.active
						? 'border-ring ring-1 ring-ring'
						: info.issues || info.state === 'failed'
							? 'border-destructive'
							: 'border-border',
					info.unreached && 'opacity-60'
				]}
				aria-pressed={info.active}
			>
				<span
					class="flex items-center gap-2.5 p-2.5"
					style:height={`${info.routes ? routerHeader : info.box.height - 2}px`}
				>
					<NodeIcon icon={info.icon} category={info.category} size="md" />
					<span class="min-w-0 flex-1">
						<span
							class={[
								'line-clamp-2 text-sm leading-tight font-medium wrap-anywhere',
								info.onfold && 'pe-5'
							]}>{info.label}</span
						>
						{#if caption}<span class="mt-1 flex gap-1.5 text-xs text-muted-foreground"
								><span class="min-w-0 flex-1 truncate">{caption}</span>{#if info.duration}<span
										class="shrink-0 tabular-nums">{info.duration}</span
									>{/if}</span
							>{/if}
					</span>
					{#if info.issues}<ProtectedIcon
							icon="warning"
							class="size-4 shrink-0 text-destructive"
						/>{:else if info.state && !info.source}<Tip label={runStateLabel(info.state)}>
							{#snippet trigger(tipProps)}
								<span {...tipProps} tabindex="-1" class="inline-flex shrink-0 self-end"
									><RunMark state={info.state ?? ''} /><span class="sr-only"
										>{runStateLabel(info.state ?? '')}</span
									></span
								>
							{/snippet}
						</Tip>{/if}
				</span>
				{#each info.routes ?? [] as route (route.port)}
					<span
						class="flex items-center gap-2 border-t px-4 text-xs"
						style:height={`${routeHeight}px`}
					>
						<span class="min-w-0 flex-1 truncate text-end" dir="auto">{route.label}</span>
						<ThemeIcon role="arrow-right" class="size-3.5 text-muted-foreground" />
					</span>
				{/each}
			</button>
		{/snippet}
	</NodeMenu>
	{#if info.onfold}<FoldButton
			class="absolute end-1 top-1"
			folded={info.folded ?? false}
			label={info.label}
			onfold={info.onfold}
		/>{/if}
	{#if info.onretry}<Button
			size="sm"
			variant="outline"
			class="nodrag nopan absolute start-1/2 top-full mt-2 -translate-x-1/2 bg-card"
			onclick={info.onretry}
			><ThemeIcon role="refresh" class="size-4" />{m.workflows_retry_from_here()}</Button
		>{/if}
	{#if info.last && info.onadd && next}
		<AddButton
			port={next.id}
			class={['absolute', next.side === 'left' ? 'end-full me-3' : 'start-full ms-3']}
			style={`top:${next.at.y}px;transform:translateY(-50%)`}
			onadd={info.onadd}
		/>{/if}
	<NodePorts {id} {info} />
</div>
