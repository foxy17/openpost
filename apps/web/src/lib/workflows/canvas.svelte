<script lang="ts">
	import {
		SvelteFlow,
		Background,
		MarkerType,
		SelectionMode,
		type Node,
		type Edge,
		type OnConnectEnd,
		type Connection
	} from '@xyflow/svelte';
	import '@xyflow/svelte/dist/style.css';
	import { mode } from 'mode-watcher';
	import { untrack } from 'svelte';
	import { roundCost } from './ai-cost';
	import CanvasControls from './canvas-controls.svelte';
	import {
		canvasMap,
		extent,
		type Box,
		type CanvasNode,
		type Point,
		type Wire
	} from './canvas-map';
	import type { CanvasNodeData, NodePort } from './canvas-node';
	import { boundsOf, startView } from './canvas-viewport';
	import EndingNode from './ending-node.svelte';
	import WorkflowNode from './node.svelte';
	import RepeatFrame from './repeat-frame.svelte';
	import RevealStep from './reveal-step.svelte';
	import WireEdge, { type WireData } from './wire.svelte';
	import {
		connectionWouldLoop,
		routeHeight,
		routerHeader,
		stepPaths,
		workflowGraph,
		type GraphNode,
		type Port
	} from './graph';
	import { stepLocations } from './operations';
	import { canRetryRun, formatDuration, runFinished } from './run-facts';
	import { runView } from './run-view';
	import { wirePath } from './wire-path';
	import InlineNotice from '#lib/components/inline-notice.svelte';
	import { workspaceCtx } from '#lib/stores/workspace.svelte.ts';
	import type { Definition, Run } from './api';
	import type { Issue } from './validation';
	import { m } from '#lib/paraglide/messages.js';

	let {
		definition,
		columns,
		offsets = {},
		folds = {},
		rounds = {},
		selectedID,
		picked = [],
		picking = false,
		run,
		issues,
		readonly = false,
		onlayout,
		onfold,
		onround,
		onselect,
		onselection,
		onpick,
		onadd,
		onconnect,
		onduplicate,
		onremove,
		onretry
	}: {
		definition: Definition;
		/** How many cards fit next to each other before a row wraps. */
		columns: number;
		/** How far each step was moved from its place in the layout. */
		offsets?: Record<string, Point>;
		folds?: Record<string, boolean>;
		/** The round on screen for each block. The last one unless someone chose another. */
		rounds?: Record<string, number>;
		selectedID: string;
		/** Steps selected together. */
		picked?: string[];
		/** A plain click adds to the selection. */
		picking?: boolean;
		run?: Run;
		issues?: Issue[];
		readonly?: boolean;
		onlayout?: (offsets: Record<string, Point>) => void;
		onfold: (id: string, folded: boolean) => void;
		onround?: (id: string, round: number) => void;
		onselect: (id: string) => void;
		onselection?: (id: string) => void;
		onpick?: (ids: string[]) => void;
		onadd?: (id: string, port: Port) => void;
		onconnect?: (source: string, target: string, port: Port) => void;
		onduplicate?: (id: string) => void;
		onremove?: (id: string) => void;
		onretry?: () => void;
	} = $props();

	type FlowNode = Node<CanvasNodeData> | Node<{ label: string; width: number; height: number }>;
	const nodeTypes = { step: WorkflowNode, repeat: RepeatFrame, end: EndingNode };
	const edgeTypes = { wire: WireEdge };

	let layoutVersion = $state(0);
	let canvasElement = $state<HTMLDivElement>();
	let width = $state(0);
	let height = $state(0);
	let revealID = $state('');
	let previousIDs: Set<string> | undefined;
	let connectionWarning = $state(false);

	/** Brings a step into view, for when the panel beside the canvas has moved to another one. */
	export function reveal(id: string) {
		revealID = cardOf(id);
	}
	export function organize() {
		onlayout?.({});
		layoutVersion++;
	}
	// Keep the library credit visible without making it a stop between the canvas and its controls.
	$effect(() => {
		void layoutVersion;
		canvasElement?.querySelector('.svelte-flow__attribution a')?.setAttribute('tabindex', '-1');
	});

	const map = $derived(canvasMap(definition, { columns, folds, offsets }));
	const boxes = $derived(new Map(map.nodes.map((node) => [node.id, node.box])));
	const bounds = $derived(boundsOf(map.nodes.map(extent)));
	const steps = $derived(
		new Map([...stepLocations(definition.steps)].map(({ step }) => [step.id, step]))
	);
	const view = $derived(runView(definition, run, rounds));
	const graph = $derived(
		workflowGraph(definition, run && { ...run, steps: [...view.results.values()] }, issues)
	);
	const infos = $derived(new Map(graph.nodes.map((node) => [node.id, node])));

	/** The card that shows a step, which may be folded away in another one. */
	function cardOf(id: string): string {
		return map.nodes.find((node) => node.steps?.includes(id))?.id ?? id;
	}

	/** One card for a row of web requests. */
	function groupInfo(ids: string[]): GraphNode | undefined {
		const inside = ids.flatMap((id) => infos.get(id) ?? []);
		if (!inside.length) return undefined;
		const [first] = inside;
		const states = inside.map((info) => info.state);
		return {
			...first,
			label: m.workflows_web_requests({ count: inside.length }),
			description: inside.every((info) => info.description === first.description)
				? first.description
				: '',
			issues: inside.reduce((sum, info) => sum + info.issues, 0),
			// A row that stopped halfway shows why, and one still on its way is running.
			state:
				states.find((state) => state && state !== 'succeeded') ??
				(run &&
				!runFinished(run.state) &&
				states.includes('succeeded') &&
				states.includes(undefined)
					? 'running'
					: states.at(-1))
		};
	}

	function pathFor(wire: Wire, places: ReadonlyMap<string, Box>) {
		const from = places.get(wire.from);
		const to = places.get(wire.to);
		if (!from || !to) return undefined;
		const frame = map.nodes.find((node) => node.id === wire.to)?.parent;
		const start = map.nodes.find((node) => node.id === wire.from);
		const top = from.y + routerHeader + (wire.row ?? 0) * routeHeight;
		return wirePath(from, to, wire, {
			frame: places.get(wire.source),
			around: frame && start?.parent !== frame ? places.get(frame) : undefined,
			row: wire.row === undefined ? undefined : { ...from, y: top, height: routeHeight }
		});
	}

	function portIDs(node: CanvasNode): { id: Port; label?: string }[] {
		const step = steps.get(node.id);
		if (step?.kind === 'repeat') {
			const other = stepPaths(step).find((path) => path.port === 'else');
			return [{ id: 'after' }, ...(other ? [{ id: other.port, label: other.label }] : [])];
		}
		const paths = step ? stepPaths(step) : [];
		return paths.length ? paths.map(({ port, label }) => ({ id: port, label })) : [{ id: 'after' }];
	}

	/** Where the lines of a card start and end, seen from its corner. */
	function portsOf(node: CanvasNode): Pick<CanvasNodeData, 'enters' | 'ports'> {
		const { box } = node;
		const at = (point: Point) => ({ x: point.x - box.x, y: point.y - box.y });
		const incoming = map.wires.find((wire) => wire.to === node.id && wire.tone !== 'again');
		const entered = incoming && pathFor(incoming, boxes);
		const enters = entered
			? { side: entered.enters, at: at(entered.points.at(-1) ?? box) }
			: { side: 'left' as const, at: { x: 0, y: box.height / 2 } };
		const ahead = enters.side === 'right' ? ('left' as const) : ('right' as const);
		return {
			enters,
			ports: portIDs(node).map((port): NodePort => {
				const wire = map.wires.find((wire) => wire.from === node.id && wire.port === port.id);
				const path = wire && pathFor(wire, boxes);
				return path
					? { ...port, side: path.leaves, at: at(path.points[0]) }
					: {
							...port,
							side: ahead,
							at: { x: ahead === 'left' ? 0 : box.width, y: box.height / 2 }
						};
			})
		};
	}

	const retryable = $derived(
		run?.state === 'failed' && canRetryRun(run, workspaceCtx.currentWorkspace?.role)
	);
	function costOfRound(id: string) {
		const inside = new Set([...stepLocations(steps.get(id)?.then)].map(({ step }) => step.id));
		return run ? roundCost(run, view.shown[id], (step) => step === id || inside.has(step)) : '';
	}
	function cardData(node: CanvasNode): CanvasNodeData | undefined {
		const { id, box, fold } = node;
		const info = node.steps ? groupInfo(node.steps) : infos.get(id);
		if (!info) return undefined;
		const { x: _x, y: _y, ...facts } = info;
		const step = steps.get(id);
		const all = view.rounds.get(id);
		const target = node.steps?.at(-1) ?? id;
		const editable = !readonly && !node.steps && !info.source;
		const inside = node.steps ?? [id];
		return {
			...facts,
			...portsOf(node),
			routes: step?.kind === 'ai_router' ? info.routes : undefined,
			box,
			readonly,
			folded: fold?.folded,
			last: Boolean(node.last),
			active: picked.length
				? inside.every((id) => picked.includes(id))
				: inside.includes(selectedID),
			duration: run && !node.steps ? formatDuration(view.results.get(id) ?? {}) : undefined,
			unreached: Boolean(run && readonly && runFinished(run.state) && !info.source && !info.state),
			rounds:
				all?.length && onround
					? {
							all,
							shown: view.shown[id],
							cost: costOfRound(id),
							onshow: (round) => onround(id, round)
						}
					: undefined,
			onselect: (event) => choose(node, event.shiftKey),
			onadd: !readonly && onadd ? (port) => onadd?.(target, port) : undefined,
			onduplicate: editable && onduplicate ? () => onduplicate(id) : undefined,
			onremove: editable && onremove ? () => onremove(id) : undefined,
			onfold: fold ? () => onfold(fold.id, !fold.folded) : undefined,
			onretry: retryable && info.state === 'failed' && step?.kind !== 'repeat' ? onretry : undefined
		};
	}

	function choose(node: CanvasNode, more: boolean) {
		if ((more || picking) && onpick) {
			if (node.id === 'source') return;
			const own = node.steps ?? [node.id];
			// The step already open belongs to the selection someone starts beside it.
			const known = picked.length || picking || !steps.has(selectedID) ? picked : [selectedID];
			const all = own.every((id) => known.includes(id));
			onpick(all ? known.filter((id) => !own.includes(id)) : [...new Set([...known, ...own])]);
		} else if (node.steps && node.fold) onfold(node.fold.id, false);
		else onselect(node.id);
	}

	const projectedNodes = $derived(
		map.nodes.flatMap((node): FlowNode[] => {
			const { id, box, kind } = node;
			const parent = node.parent && boxes.get(node.parent);
			const place = {
				id,
				type: kind,
				width: box.width,
				height: box.height,
				parentId: parent ? node.parent : undefined,
				position: { x: box.x - (parent ? parent.x : 0), y: box.y - (parent ? parent.y : 0) }
			};
			if (kind === 'end')
				return [
					{
						...place,
						zIndex: 3,
						draggable: false,
						selectable: false,
						focusable: false,
						data: { label: node.label ?? '', width: box.width, height: box.height }
					}
				];
			const data = cardData(node);
			if (!data) return [];
			const frame = kind === 'repeat';
			return [
				{
					...place,
					data,
					selected: data.active,
					zIndex: frame ? 1 : 3,
					class: frame ? 'workflow-frame' : undefined,
					dragHandle: frame ? '.workflow-frame-bar' : undefined
				}
			];
		})
	);
	let nodes = $state.raw<FlowNode[]>([]);
	$effect(() => {
		nodes = projectedNodes;
	});

	$effect(() => {
		const ids = map.nodes.map((node) => node.id);
		const selected = cardOf(selectedID);
		if (!readonly && previousIDs && !previousIDs.has(selected) && ids.includes(selected))
			revealID = selected;
		previousIDs = new Set(ids);
	});

	/** The cards where they are right now, also while one is being dragged. */
	const liveBoxes = $derived.by(() => {
		const live = new Map<string, Box>();
		for (const { id, position, parentId, width = 0, height = 0 } of nodes) {
			const parent = parentId ? live.get(parentId) : undefined;
			live.set(id, {
				x: position.x + (parent?.x ?? 0),
				y: position.y + (parent?.y ?? 0),
				width,
				height
			});
		}
		return live;
	});
	const edges = $derived(
		map.wires.flatMap((wire): Edge<WireData>[] => {
			const path = pathFor(wire, liveBoxes);
			if (!path) return [];
			const from = map.nodes.find((node) => node.id === wire.from);
			// The card may stand in for the step whose line this is.
			const handles = from ? portIDs(from).map((port) => port.id) : [];
			const { add } = wire;
			const inside = map.nodes.find((node) => node.id === wire.to)?.parent;
			const step = steps.get(wire.source);
			const route = step && stepPaths(step).find(({ port }) => port === wire.port)?.label;
			const color = wire.tone === 'plain' ? 'var(--muted-foreground)' : toneColors[wire.tone];
			return [
				{
					id: wire.id,
					type: 'wire',
					source: wire.from,
					target: wire.to,
					sourceHandle: handles.includes(wire.port) ? wire.port : handles[0],
					// A line into or out of a block passes behind the title and result on its frame.
					zIndex: from?.parent === inside ? 2 : 0,
					// Lines show step order and are never selected, so they must not cover the buttons.
					interactionWidth: 0,
					markerEnd: { type: MarkerType.Arrow, color, strokeWidth: 1.5 },
					data: {
						path,
						tone: wire.tone,
						label: wire.label,
						route,
						port: wire.port,
						onadd: !readonly && add && onadd ? () => onadd?.(add.id, add.port) : undefined
					}
				}
			];
		})
	);
	const toneColors = {
		passed: 'var(--success-foreground)',
		exhausted: 'var(--warning-foreground)',
		again: 'var(--foreground)'
	};

	/** Remembers how far cards were moved from where the layout puts them. */
	function remember(moved: readonly FlowNode[]) {
		const next = { ...offsets };
		for (const { id, position } of moved) {
			const start = projectedNodes.find((node) => node.id === id)?.position;
			if (!start) continue;
			const before = offsets[id] ?? { x: 0, y: 0 };
			next[id] = { x: before.x + position.x - start.x, y: before.y + position.y - start.y };
		}
		onlayout?.(next);
	}

	function outputPort(handle: string | null | undefined): Port {
		if (handle?.startsWith('route:')) return `route:${handle.slice(6)}`;
		return handle === 'then' || handle === 'else' || handle === 'fallback_steps' ? handle : 'after';
	}
	/** The step a line from a card starts at. A folded card continues after its last one. */
	function sourceStep(id: string): string {
		return map.nodes.find((node) => node.id === id)?.steps?.at(-1) ?? id;
	}
	function validConnection({ source, target }: Pick<Connection, 'source' | 'target'>) {
		return (
			!readonly && steps.has(target) && !connectionWouldLoop(definition, sourceStep(source), target)
		);
	}
	const connectEnd: OnConnectEnd = (_event, state) => {
		if (readonly) return;
		if (!state.isValid && state.fromHandle && state.toHandle) {
			const source = state.fromHandle.type === 'source' ? state.fromNode?.id : state.toNode?.id;
			const target = state.fromHandle.type === 'target' ? state.fromNode?.id : state.toNode?.id;
			connectionWarning = Boolean(
				source && target && connectionWouldLoop(definition, sourceStep(source), target)
			);
			return;
		}
		if (!state.isValid && !state.toNode && state.fromNode && state.fromHandle?.type === 'source')
			onadd?.(sourceStep(state.fromNode.id), outputPort(state.fromHandle.id));
	};
	function connect(connection: Connection) {
		if (validConnection(connection))
			onconnect?.(
				sourceStep(connection.source),
				connection.target,
				outputPort(connection.sourceHandle)
			);
	}
</script>

<div
	bind:this={canvasElement}
	bind:clientWidth={width}
	bind:clientHeight={height}
	dir="ltr"
	class={['workflow-canvas relative h-full min-h-0 bg-background', readonly && 'recorded']}
	aria-label={m.workflows_canvas()}
>
	{#if connectionWarning}
		<div class="absolute start-3 end-3 top-16 z-10 max-w-xl">
			<InlineNotice
				tone="warning"
				message={m.workflows_connection_loop()}
				onDismiss={() => (connectionWarning = false)}
				dismissLabel={m.common_close()}
			/>
		</div>
	{/if}
	{#key layoutVersion}{#if width && height}
			<!-- Canvas selection events must not subscribe to the authored selection they update. -->
			<SvelteFlow
				initialViewport={untrack(() => startView(bounds, width, height))}
				onselectionchange={({ nodes: selected }) =>
					untrack(() => {
						if (readonly) return;
						const ids = selected.flatMap(
							({ id }) =>
								map.nodes.find((node) => node.id === id)?.steps ?? (steps.has(id) ? [id] : [])
						);
						if (selected.length > 1) {
							if (ids.length > 1 && ids.toString() !== picked.toString()) onpick?.(ids);
						} else if (selected[0] && !picked.length && selected[0].id !== cardOf(selectedID))
							onselection?.(sourceStep(selected[0].id));
					})}
				onnodeclick={({ event, node }) => {
					// Selecting a node re-renders it, which can replace the node button
					// between pointerdown and pointerup and swallow its click. The wrapper
					// still receives that click, so open the inspector from here too.
					const target = event.target;
					if (
						readonly ||
						event.shiftKey ||
						picking ||
						(target instanceof Element &&
							target.closest('button, .nodrag, .svelte-flow__handle, .workflow-frame-bar'))
					)
						return;
					const card = map.nodes.find(({ id }) => id === node.id);
					if (card && card.kind !== 'end') choose(card, false);
				}}
				onkeydown={(event) => {
					if (readonly || !event.defaultPrevented || !event.key.startsWith('Arrow')) return;
					const target = event.target;
					if (!(target instanceof HTMLElement) || !target.closest('.svelte-flow__node')) return;
					// SvelteFlow has applied the keyboard nudge before this event bubbles.
					remember(nodes.filter((node) => node.selected));
				}}
				onnodedragstop={({ nodes: moved }) => remember(moved)}
				bind:nodes
				{edges}
				{nodeTypes}
				{edgeTypes}
				proOptions={{ hideAttribution: true }}
				minZoom={0.15}
				maxZoom={1.75}
				nodesDraggable={!readonly}
				nodesConnectable={!readonly}
				edgesFocusable={false}
				elevateNodesOnSelect={false}
				zIndexMode="manual"
				deleteKey={[]}
				multiSelectionKey={null}
				selectionKey={onpick ? 'Shift' : null}
				selectionMode={SelectionMode.Partial}
				isValidConnection={validConnection}
				onconnectstart={() => (connectionWarning = false)}
				onclickconnectstart={() => (connectionWarning = false)}
				onconnectend={connectEnd}
				onclickconnectend={connectEnd}
				onbeforeconnect={(connection) => {
					// The authored document projects edges; XYFlow must not keep an independent edge.
					connect(connection);
					return false;
				}}
				colorMode={mode.current ?? 'light'}
				ariaLabelConfig={{
					'node.a11yDescription.keyboardDisabled': readonly
						? m.workflows_node_keyboard_readonly_help()
						: m.workflows_node_keyboard_help(),
					'controls.ariaLabel': m.common_zoom(),
					'controls.zoomIn.ariaLabel': m.common_zoom_in(),
					'controls.zoomOut.ariaLabel': m.common_zoom_out(),
					'controls.fitView.ariaLabel': m.image_editor_fit_canvas()
				}}
			>
				<RevealStep
					id={revealID}
					canvas={canvasElement}
					onreveal={(id) => {
						if (revealID === id) revealID = '';
					}}
				/>
				<Background
					gap={24}
					size={1}
					patternColor="color-mix(in oklch, var(--muted-foreground) 30%, transparent)"
				/>
				<CanvasControls {bounds} {width} {height} />
			</SvelteFlow>
		{/if}{/key}
</div>

<style>
	.workflow-canvas {
		--xy-background-color: var(--background);
		--xy-edge-label-background-color: var(--background);
		--xy-edge-label-color: var(--foreground);
		--xy-minimap-background-color: var(--card);
	}
	/* Lines only show step order; the insert buttons drawn over them must receive the click. */
	.workflow-canvas :global(.svelte-flow__edge) {
		pointer-events: none;
	}
	/* The canvas moves and selects through a frame. Only its title bar takes the pointer. */
	.workflow-canvas :global(.workflow-frame) {
		pointer-events: none !important;
	}
	/* The lines out of a block start at its last step. Its own handle only serves editing. */
	.recorded :global(.workflow-frame .svelte-flow__handle) {
		opacity: 0;
	}
	.workflow-canvas :global(.workflow-wire-start) {
		translate: 50% 0;
	}
	.workflow-canvas :global(.workflow-wire-end) {
		translate: -50% 0;
	}
</style>
