<!-- The steps of a Repeat block sit inside this frame. -->
<script lang="ts">
	import type { Node, NodeProps } from '@xyflow/svelte';
	import { Button } from '@openpost/ui/components/button';
	import { ThemeIcon } from '@openpost/ui/themes/icons/index';
	import { m } from '#lib/paraglide/messages.js';
	import type { CanvasNodeData } from './canvas-node';
	import FoldButton from './fold-button.svelte';
	import NodeIcon from './node-icon.svelte';
	import NodeMenu from './node-menu.svelte';
	import NodePorts from './node-ports.svelte';

	let { id, data: info }: NodeProps<Node<CanvasNodeData>> = $props();
	const shown = $derived(info.rounds?.all.find((round) => round.round === info.rounds?.shown));
	const verdict = $derived(
		shown?.passed === undefined
			? ''
			: shown.passed
				? m.workflows_repeat_passed()
				: m.workflows_repeat_not_passed()
	);
</script>

<div
	class={['frame relative rounded-2xl border', info.active && 'ring-1 ring-ring']}
	style:width={`${info.box.width}px`}
	style:height={`${info.box.height}px`}
>
	<div class="workflow-frame-bar pointer-events-auto flex h-11 items-center gap-2 px-2 pt-1">
		<div class="solid flex min-w-0 items-center gap-1 rounded-md">
			{#if info.onfold}<FoldButton folded={false} label={info.label} onfold={info.onfold} />{/if}
			<NodeMenu {info} onopen={info.onselect}>
				{#snippet children(keys)}
					<button
						type="button"
						class="flex max-w-full min-w-0 items-center gap-2 rounded-md px-1.5 py-1 text-start hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
						aria-pressed={info.active}
						onkeydown={keys}
						onclick={info.onselect}
					>
						<NodeIcon icon={info.icon} category={info.category} size="xs" />
						<span class="truncate text-sm font-medium">{info.label}</span>
						<span
							class={[
								'shrink-0 text-xs',
								info.issues ? 'text-destructive' : 'text-muted-foreground'
							]}>{info.issues ? m.common_needs_attention() : info.description}</span
						>
					</button>
				{/snippet}
			</NodeMenu>
		</div>
		<div class="solid ms-auto flex shrink-0 items-center gap-1 rounded-md">
			{#each info.rounds?.all ?? [] as { round } (round)}<Button
					variant={round === info.rounds?.shown ? 'secondary' : 'ghost'}
					size="sm"
					class="nodrag nopan h-7 px-2 text-xs [@media(pointer:coarse)]:h-11"
					aria-pressed={round === info.rounds?.shown}
					onclick={() => info.rounds?.onshow(round)}>{m.workflows_round({ number: round })}</Button
				>{/each}
			{#if info.onadd}<Button
					variant="ghost"
					size="sm"
					class="nodrag nopan h-7 px-2 text-xs [@media(pointer:coarse)]:h-11"
					onclick={() => info.onadd?.('then')}
					><ThemeIcon role="add" class="size-3.5" />{m.workflows_add_step()}</Button
				>{/if}
		</div>
	</div>
	{#if verdict}<p
			class="solid absolute bottom-1.5 left-1/2 flex max-w-[calc(100%-2rem)] -translate-x-1/2 items-center gap-1.5 rounded-md px-1 text-xs text-muted-foreground"
		>
			<span
				class={[
					'shrink-0 font-medium',
					shown?.passed ? 'text-success-foreground' : 'text-foreground'
				]}>{verdict}</span
			>
			{#if info.rounds?.cost}<span class="shrink-0 tabular-nums">{info.rounds.cost}</span>{/if}
			{#if shown?.feedback}<span class="truncate" dir="auto">{shown.feedback}</span>{/if}
		</p>{/if}
	<NodePorts {id} {info} />
</div>

<style>
	/* A line into the block passes behind these. */
	.solid {
		background: color-mix(in oklab, var(--frame-color) 6%, var(--background));
	}
	.frame {
		--frame-color: var(--chart-4);
		background: color-mix(in oklab, var(--frame-color) 6%, transparent);
		border-color: color-mix(in oklab, var(--frame-color) 45%, var(--border));
	}
</style>
