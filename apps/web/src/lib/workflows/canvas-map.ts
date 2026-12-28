import type { Definition, Step } from './api';
import { isBranch } from './catalog';
import { routeHeight, routerHeader, stepPaths, type Branch, type Port } from './graph';
import { m } from '#lib/paraglide/messages.js';

export type Point = { x: number; y: number };
export type Box = Point & { width: number; height: number };

export type CanvasView = {
	columns: number;
	/** Blocks start open and rows of web requests start folded, until someone changes that. */
	folds: Record<string, boolean>;
	/** How far someone moved a step from its place in the layout. */
	offsets: Record<string, Point>;
};

export type CanvasNode = {
	id: string;
	kind: 'step' | 'repeat' | 'end';
	box: Box;
	/** The Repeat frame around it. */
	parent?: string;
	/** Every step a folded card stands for. */
	steps?: string[];
	fold?: { id: string; folded: boolean };
	/** Nothing follows, so the card itself offers the next step. */
	last?: boolean;
	/** What an ending says. */
	label?: string;
	/** The step an ending belongs to. */
	of?: string;
	/** How far lines run beside the card on each side, so that a frame goes around them too. */
	reach?: { left: number; right: number };
};

export type WireTone = 'plain' | 'passed' | 'exhausted' | 'again';
export type Wire = {
	id: string;
	source: string;
	target: string;
	port: Port;
	/** The cards the line touches, when a frame or a folded card stands in for the step. */
	from: string;
	to: string;
	tone: WireTone;
	label?: string;
	/** Keeps the two exits of a block apart. */
	shift: number;
	/** Leaves a branch downwards and enters its path from the side. */
	elbow: boolean;
	/** The row of a router card the line starts at. It names the path already. */
	row?: number;
	/** Where the line goes down beside the cards between its two ends. */
	lane?: number;
	add?: { id: string; port: Port };
};

export const CARD = { width: 208, height: 76 };
const GAP = 56;
const PITCH = CARD.width + GAP;
const FRAME = { side: 24, top: 60, bottom: 52 };
const ENDING = { width: 88, height: 24 };
const EXIT_SHIFT = 20;
/** Two lines that go down next to each other need room for a button on each. */
const COLUMN_SHIFT = 56;
/** Between the cards and a line beside them, and between two such lines: room for a finger. */
const LANE = 44;
const GROUP_SIZE = 3;
const MIN_COLUMNS_BESIDE_FRAME = 5;

/** Where a path stops for now, and what the next line from there looks like. */
type End = Pick<Wire, 'port' | 'from'> &
	Partial<Pick<Wire, 'label' | 'tone' | 'shift' | 'elbow' | 'row' | 'lane'>> & {
		id: string;
		fixed?: boolean;
	};

/** Rows that alternate between left to right and right to left. */
type Rows = {
	left: number;
	columns: number;
	column: number;
	turn: 1 | -1;
	y: number;
	height: number;
	/** Cards still to come, when a short last row must end at the right. */
	remaining?: number;
};

type Item = { steps: Step[]; group?: string };

function rowsAt(left: number, y: number, columns: number): Rows {
	return { left, y, columns, column: 0, turn: 1, height: 0 };
}

/** The next card starts a new row. */
const full = (rows: Rows) => rows.column < 0 || rows.column >= rows.columns;

function place(rows: Rows, height = CARD.height): Box {
	if (full(rows)) {
		rows.y += rows.height + GAP;
		rows.height = 0;
		rows.turn = rows.turn === 1 ? -1 : 1;
		const short = Math.max(0, rows.columns - (rows.remaining ?? rows.columns));
		rows.column = rows.turn === 1 ? short : rows.columns - 1;
	}
	const box = { x: rows.left + rows.column * PITCH, y: rows.y, width: CARD.width, height };
	rows.column += rows.turn;
	rows.height = Math.max(rows.height, height);
	if (rows.remaining) rows.remaining--;
	return box;
}

function nextRow(rows: Rows) {
	if (rows.height) rows.y += rows.height + GAP;
	Object.assign(rows, { column: 0, turn: 1, height: 0 });
}

function isWebRequest(step: Step) {
	return step.kind === 'http_request' || step.kind === 'read_feed';
}

/** Whether a step is one card with nothing inside it. */
function isPlain(step: Step) {
	return step.kind !== 'repeat' && step.kind !== 'ai_router' && !isBranch(step.kind);
}

/** The card with the lines beside it. */
export function extent({ box, reach }: Pick<CanvasNode, 'box' | 'reach'>): Box {
	if (!reach) return box;
	return { ...box, x: box.x - reach.left, width: box.width + reach.left + reach.right };
}

function around(boxes: Box[]): Box {
	const x = Math.min(...boxes.map((box) => box.x));
	const y = Math.min(...boxes.map((box) => box.y));
	return {
		x: x - FRAME.side,
		y: y - FRAME.top,
		width: Math.max(...boxes.map((box) => box.x + box.width)) - x + FRAME.side * 2,
		height: Math.max(...boxes.map((box) => box.y + box.height)) - y + FRAME.top + FRAME.bottom
	};
}

/** From -1 to 1, to spread lines evenly around the middle of a card. */
const spread = (i: number, count: number) => (count > 1 ? (2 * i) / (count - 1) - 1 : 0);

const separate = (a: Box, b: Box) =>
	a.x >= b.x + b.width || b.x >= a.x + a.width || a.y >= b.y + b.height || b.y >= a.y + a.height;

/** Places the authored steps on the canvas. The saved workflow never depends on it. */
export function canvasMap(definition: Definition, { columns, folds, offsets }: CanvasView) {
	const nodes: CanvasNode[] = [];
	const wires: Wire[] = [];

	function add(node: CanvasNode) {
		nodes.push(node);
		return node;
	}

	function connect(ends: End[], target: string, to = target) {
		for (const { id, port, from, fixed, ...look } of ends)
			wires.push({
				tone: 'plain',
				shift: 0,
				elbow: false,
				...look,
				id: `${id}:${port}:${target}${fixed ? ':exhausted' : ''}`,
				source: id,
				target,
				port,
				from,
				to,
				add: fixed ? undefined : { id, port }
			});
	}

	function finish(ends: End[]) {
		for (const { from, port } of ends) {
			const node = nodes.find((node) => node.id === from);
			if (node && port === 'after') node.last = true;
		}
	}

	function ending(end: End, label: string, at: Point) {
		const id = `end:${end.id}:${end.fixed ? 'exhausted' : end.port}`;
		add({ id, kind: 'end', label, of: end.id, box: { ...ENDING, ...at } });
		connect([end], id);
	}

	/** Splits a list into single steps and rows of web requests. */
	function items(steps: Step[]): Item[] {
		const result: Item[] = [];
		for (let i = 0; i < steps.length;) {
			let end = i;
			while (end < steps.length && isWebRequest(steps[end])) end++;
			if (end - i >= GROUP_SIZE) {
				const group = `group:${steps[i].id}`;
				if (folds[group] ?? true) result.push({ steps: steps.slice(i, end), group });
				else {
					const [first, ...others] = steps.slice(i, end);
					result.push({ steps: [first], group }, ...others.map((step) => ({ steps: [step] })));
				}
				i = end;
			} else result.push({ steps: [steps[i++]] });
		}
		return result;
	}

	function card({ steps, group }: Item, box: Box, ends: End[], parent?: string): End[] {
		const [step] = steps;
		const folded = steps.length > 1;
		const id = folded && group ? group : step.id;
		add({
			id,
			kind: 'step',
			box,
			parent,
			steps: folded ? steps.map((step) => step.id) : undefined,
			fold: group ? { id: group, folded } : undefined
		});
		connect(ends, step.id, id);
		return [{ id: steps.at(-1)?.id ?? step.id, port: 'after', from: id }];
	}

	/** `final` means the run is over after these steps. */
	function sequence(
		steps: Step[],
		rows: Rows,
		ends: End[],
		final: boolean,
		parent?: string
	): End[] {
		const list = items(steps);
		for (const [index, item] of list.entries()) {
			const [step] = item.steps;
			const last = final && index === list.length - 1;
			if (step.kind === 'repeat') {
				ends = repeat(step, rows, ends, last);
				const rest = list.slice(index + 1);
				const stack = beside(rows, rest);
				if (!stack.length) continue;
				for (const [i, item] of rest.entries()) ends = card(item, stack[i], ends);
				return ends;
			}
			ends =
				item.group || isPlain(step)
					? card(item, place(rows), ends, parent)
					: branch(step, rows, ends, last, parent);
		}
		return ends;
	}

	function branch(step: Step, rows: Rows, ends: End[], final: boolean, parent?: string): End[] {
		const paths = stepPaths(step);
		const filled = paths.filter((path) => path.steps.length);
		const router = step.kind === 'ai_router';
		const height = router ? routerHeader + paths.length * routeHeight : CARD.height;
		const inline = final && filled.length === 1 && paths.length === 2;
		const crossing = !final && !filled.length;
		if (!inline && !crossing) nextRow(rows);
		const card = add({ id: step.id, kind: 'step', box: place(rows, height), parent });
		connect(ends, step.id);
		const exits = paths.map(({ port, label }): End => ({
			id: step.id,
			port,
			from: step.id,
			label
		}));
		if (inline) {
			const at = paths.indexOf(filled[0]);
			const [next] = filled[0].steps;
			const wraps = full(rows) || !isPlain(next);
			const end = besideEnding(card, rows, exits, at, wraps);
			return sequence(filled[0].steps, rows, [end], true, parent);
		}
		if (router) for (const [i, exit] of exits.entries()) Object.assign(exit, { row: i, label: '' });
		return crossing ? across(card, rows, exits) : along(card, rows, paths, exits, final, parent);
	}

	/** One path goes on in the row and the other ends the run right below the card. */
	function besideEnding(
		{ box }: CanvasNode,
		rows: Rows,
		exits: End[],
		at: number,
		/** The path goes on below, or starts with a step that may do so. */
		wraps: boolean
	): End {
		const shift = wraps ? COLUMN_SHIFT : 0;
		const drop = wraps ? GAP : GAP / 2;
		rows.height = Math.max(rows.height, box.height + drop + ENDING.height);
		ending({ ...exits[1 - at], shift: -shift }, m.workflows_end_run(), {
			x: box.x + (box.width - ENDING.width) / 2 - shift,
			y: box.y + box.height + drop
		});
		return { ...exits[at], shift };
	}

	/** Every path is empty, so all of them lead to the next step. */
	function across(card: CanvasNode, rows: Rows, exits: End[]): End[] {
		const { box } = card;
		const { turn } = rows;
		const lanes = exits.length > 1 && exits[0].row !== undefined;
		// The rows of a card are too close for buttons, so its lines go down next to each other.
		if (lanes) rows.column = turn === 1 ? rows.columns : -1;
		const shift = full(rows) ? COLUMN_SHIFT : EXIT_SHIFT;
		const edge = turn === 1 ? box.x + box.width : box.x;
		if (lanes) {
			const room = exits.length * LANE;
			card.reach = turn === 1 ? { left: 0, right: room } : { left: room, right: 0 };
		}
		return exits.map((exit, i) => ({
			...exit,
			shift: spread(i, exits.length) * shift,
			lane: lanes ? edge + turn * LANE * (exits.length - i) : undefined
		}));
	}

	/** The paths lie below each other and meet again in the row after them. */
	function along(
		card: CanvasNode,
		rows: Rows,
		paths: Branch[],
		exits: End[],
		final: boolean,
		parent?: string
	): End[] {
		const { box } = card;
		const beside = rows.columns > 1;
		const left = rows.left + (beside ? PITCH : 0);
		const first = nodes.length;
		const edges = () => {
			const boxes = nodes.slice(first).map(extent);
			return {
				left: Math.min(lane, ...(beside ? [] : boxes.map((box) => box.x))),
				right: Math.max(...boxes.map((box) => box.x + box.width))
			};
		};
		const tails: { ends: End[]; back: boolean }[] = [];
		/** Whether the ends met last have no other path below them. */
		let lowest = false;
		let lane = box.x;
		let y = beside ? box.y : box.y + box.height + GAP;
		for (const [i, { port, steps }] of paths.entries()) {
			// A fallback path always ends the run.
			const over = final || port === 'fallback_steps';
			if (!steps.length && !over) continue;
			// Below each other, only the first path can be reached without passing another one.
			const direct = beside || (exits[i].row === undefined && nodes.length === first);
			if (!direct) lane = edges().left - LANE;
			const entry: End = { ...exits[i], elbow: true, lane: direct ? undefined : lane };
			if (steps.length) {
				const inner = rowsAt(left, y, Math.max(1, rows.columns - 1));
				const ends = sequence(steps, inner, [entry], over, parent);
				lowest = !over;
				if (over) finish(ends);
				else tails.push({ ends, back: inner.columns > 1 && inner.turn === -1 });
				y = inner.y + inner.height + GAP;
			} else {
				lowest = false;
				ending(entry, m.workflows_end_run(), { x: left, y: y + ENDING.height });
				y += ENDING.height * 2 + GAP / 2;
			}
		}
		// The last path has nothing below it. The others go down beside the cards.
		let { right } = edges();
		let behind = left;
		const passing = (end: End, back: boolean): End => {
			const start = nodes.find((node) => node.id === end.from)?.box.x ?? 0;
			if (end.lane !== undefined && end.lane < start) return end;
			return { ...end, lane: back ? (behind -= LANE) : (right += LANE) };
		};
		const meeting = tails.flatMap(({ ends, back }, i) =>
			lowest && i === tails.length - 1 ? ends : ends.map((end) => passing(end, back))
		);
		lane = edges().left;
		for (const [i, { port, steps }] of paths.entries())
			if (!steps.length && !final && port !== 'fallback_steps')
				meeting.push({ ...exits[i], lane: (lane -= LANE) });
		card.reach = { left: box.x - lane, right: Math.max(0, right - box.x - box.width) };
		rows.height = Math.max(rows.height, y - GAP - rows.y);
		rows.column = rows.columns;
		nextRow(rows);
		return meeting.map((end, i) => ({ ...end, shift: spread(i, meeting.length) * COLUMN_SHIFT }));
	}

	function repeat(step: Step, rows: Rows, ends: End[], final: boolean): End[] {
		const settings = step.repeat;
		const folded = folds[step.id] ?? false;
		const fold = { id: step.id, folded };
		const other = settings?.on_exhausted === 'steps' ? (step.else ?? []) : [];
		let from = step.id;
		let row: number;
		let bottom: number;
		let used: number;
		if (folded) {
			const box = place(rows);
			add({ id: step.id, kind: 'step', box, fold });
			connect(ends, step.id);
			row = box.y;
			bottom = rows.y + rows.height;
			used = Math.round((box.x - rows.left) / PITCH) + 1;
		} else {
			nextRow(rows);
			const body = step.then ?? [];
			const list = items(body);
			const wide = rows.columns >= MIN_COLUMNS_BESIDE_FRAME ? rows.columns - 2 : rows.columns;
			const inner = rowsAt(rows.left, rows.y + FRAME.top, Math.max(1, Math.min(list.length, wide)));
			// A round ends at the right, beside its exits.
			if (list.every(({ steps }) => steps.every(isPlain))) {
				inner.remaining = list.length;
				if (Math.ceil(list.length / inner.columns) % 2 === 0) {
					inner.turn = -1;
					inner.column = inner.columns - 1;
				}
			}
			const frame = add({ id: step.id, kind: 'repeat', box: { ...place({ ...inner }) }, fold });
			const first = nodes.length;
			const tail = sequence(body, inner, [], false, step.id);
			const inside = nodes.slice(first);
			frame.box = around(inside.length ? inside.map(extent) : [frame.box]);
			connect(ends, step.id, inside[0]?.id);
			if (inside.length && tail.length === 1) from = tail[0].from;
			const last = tail.at(-1)?.from;
			if (last && inside.length && (settings?.max_rounds ?? 0) > 1)
				wires.push({
					id: `${step.id}:again`,
					source: step.id,
					target: step.id,
					port: 'then',
					from: last,
					to: inside[0].id,
					tone: 'again',
					// One column has no room for it, and the title says how many rounds there are.
					label:
						inner.columns > 1
							? m.workflows_repeat_again({ count: settings?.max_rounds ?? 0 })
							: undefined,
					shift: 0,
					elbow: false
				});
			row = inside.find((node) => node.id === from)?.box.y ?? frame.box.y + FRAME.top;
			bottom = frame.box.y + frame.box.height;
			used = Math.round((frame.box.width - FRAME.side * 2 + GAP) / PITCH);
		}
		// The exits need one column for their labels and one for what follows.
		const column = used + 1;
		const roomy = column < rows.columns && (!folded || rows.turn === 1);
		const apart = roomy ? EXIT_SHIFT : COLUMN_SHIFT;
		const passed: End = {
			id: step.id,
			port: 'after',
			from,
			label: m.workflows_repeat_passed(),
			tone: 'passed',
			shift: -apart
		};
		const exhausted: End = {
			...passed,
			label: m.workflows_repeat_out_of_rounds(),
			tone: 'exhausted',
			shift: apart,
			...(settings?.on_exhausted === 'steps' ? { port: 'else' } : { fixed: true })
		};
		const stops = settings?.on_exhausted === 'stop';
		const open = [passed, ...(stops || other.length ? [] : [exhausted])];

		const center = row + (CARD.height - ENDING.height) / 2;
		const side = rows.left + column * PITCH;
		if (roomy) Object.assign(rows, { column, turn: 1, y: row, height: bottom - row });
		else {
			rows.y = Math.max(rows.y, bottom);
			Object.assign(rows, { column: 0, turn: 1, height: 0 });
			rows.y += GAP;
		}
		const endings = [
			...(final ? open.map((end) => ({ end, label: m.workflows_end_run() })) : []),
			...(stops ? [{ end: exhausted, label: m.workflows_stop_run() }] : [])
		];
		for (const [i, { end, label }] of endings.entries()) {
			const shift = end.shift ?? 0;
			ending(
				end,
				label,
				roomy
					? { x: side, y: center + shift }
					: { x: rows.left + i * (ENDING.width + GAP), y: rows.y }
			);
		}
		if (!roomy && endings.length) rows.y += ENDING.height + GAP;
		const result = final ? [] : open;
		if (!other.length) return result;
		if (roomy) nextRow(rows);
		const tail = sequence(other, rows, [exhausted], final);
		if (final) finish(tail);
		nextRow(rows);
		return final ? [] : [...result, ...tail];
	}

	/** Stacks the last few steps upwards beside a frame when that space is free. */
	function beside(rows: Rows, rest: Item[]): Box[] {
		if (rest.length < 2 || rows.column !== rows.columns - 1 || rows.turn !== 1) return [];
		if (!rest.every(({ steps }) => steps.every(isPlain))) return [];
		const boxes = rest.map((_, i) => ({
			...CARD,
			x: rows.left + rows.column * PITCH,
			y: rows.y - i * (CARD.height + GAP - 12)
		}));
		const free = boxes.every((box) =>
			nodes.every((node) => separate(box, { ...node.box, height: node.box.height + GAP / 2 }))
		);
		return free ? boxes : [];
	}

	const rows = rowsAt(0, 0, Math.max(1, columns));
	add({ id: 'source', kind: 'step', box: place(rows) });
	const start: End = { id: 'source', port: 'after', from: 'source' };
	finish(sequence(definition.steps ?? [], rows, [start], true));

	return { nodes: moved(nodes, offsets), wires };
}

function moved(nodes: CanvasNode[], offsets: CanvasView['offsets']): CanvasNode[] {
	const placed = nodes.map((node) => {
		const shifts = [offsets[node.of ?? node.id], node.parent && offsets[node.parent]];
		const box = { ...node.box };
		for (const shift of shifts) {
			if (!shift) continue;
			box.x += shift.x;
			box.y += shift.y;
		}
		return { ...node, box };
	});
	for (const frame of placed) {
		if (frame.kind !== 'repeat') continue;
		const inside = placed.filter((node) => node.parent === frame.id);
		if (inside.length) frame.box = around(inside.map(extent));
	}
	return placed;
}
