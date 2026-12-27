import { describe, expect, it } from 'vitest';
import type { Definition, Step } from './api';
import { CARD, canvasMap, type Box, type CanvasView, type Point } from './canvas-map';
import { routeHeight, routerHeader } from './graph';
import { newRepeat } from './repeat';
import { wirePath } from './wire-path';

const step = (id: string, kind: Step['kind'] = 'code', extra: Partial<Step> = {}): Step => ({
	id,
	kind,
	name: id,
	inputs: {},
	...extra
});
const list = (prefix: string, count: number, kind?: Step['kind']) =>
	Array.from({ length: count }, (_, i) => step(`${prefix}${i + 1}`, kind));
const repeat = (
	body: Step[],
	settings: Partial<NonNullable<Step['repeat']>> = {},
	other?: Step[]
) => step('loop', 'repeat', { repeat: { ...newRepeat(), ...settings }, then: body, else: other });

function map(steps: Step[], view: Partial<CanvasView> = {}) {
	const definition: Definition = { schema: 1, source: { kind: 'manual' }, steps };
	const { nodes, wires } = canvasMap(definition, { columns: 6, folds: {}, offsets: {}, ...view });
	const box = (id: string) => nodes.find((node) => node.id === id)!.box;
	return {
		nodes,
		wires,
		box,
		wire: (id: string) => wires.find((wire) => wire.id === id)!,
		/** Reading order as rows of IDs, left to right. */
		rows: [...new Set(nodes.map((node) => node.box.y))]
			.sort((a, b) => a - b)
			.map((y) =>
				nodes
					.filter((node) => node.box.y === y && node.kind === 'step')
					.sort((a, b) => a.box.x - b.box.x)
					.map((node) => node.id)
			)
			.filter((row) => row.length)
	};
}

function overlaps({ nodes }: ReturnType<typeof map>) {
	const cards = nodes.filter((node) => node.kind !== 'repeat');
	return cards.flatMap((a, i) =>
		cards
			.slice(i + 1)
			.filter(
				(b) =>
					a.box.x < b.box.x + b.box.width &&
					b.box.x < a.box.x + a.box.width &&
					a.box.y < b.box.y + b.box.height &&
					b.box.y < a.box.y + a.box.height
			)
			.map((b) => `${a.id}/${b.id}`)
	);
}

describe('wrapped layout', () => {
	it('fills rows in alternating directions', () => {
		expect(map(list('s', 6), { columns: 3 }).rows).toEqual([
			['source', 's1', 's2'],
			['s5', 's4', 's3'],
			['s6']
		]);
	});

	it('keeps a condition with one path in the same rows and says where the other ends', () => {
		const result = map([step('check', 'condition', { then: list('s', 5) })], { columns: 4 });
		expect(result.rows).toEqual([
			['source', 'check', 's1', 's2'],
			['s5', 's4', 's3']
		]);
		expect(result.wire('check:then:s1')).toMatchObject({ label: 'Yes', add: { port: 'then' } });
		expect(result.wire('check:else:end:check:else')).toMatchObject({ label: 'No' });
		expect(overlaps(result)).toEqual([]);
	});

	it('stacks the paths of a branch when they meet again', () => {
		const result = map([
			step('check', 'condition', { then: list('yes', 2), else: list('no', 1) }),
			step('next')
		]);
		expect(result.box('no1').y).toBeGreaterThan(result.box('yes2').y);
		expect(result.box('next').y).toBeGreaterThan(result.box('no1').y);
		expect(result.box('next').x).toBe(result.box('check').x);
		expect(
			result.wires.filter((wire) => wire.target === 'next').map((wire) => wire.source)
		).toEqual(['yes2', 'no1']);
		expect(overlaps(result)).toEqual([]);
	});

	it.each([1, 2, 3, 6])('never puts two cards in one place with %i columns', (columns) => {
		const router = step('router', 'ai_router', {
			routes: [
				{ id: 'a', label: 'A', description: '', steps: list('a', 3) },
				{ id: 'b', label: 'B', description: '', steps: [] }
			],
			fallback: 'fallback_branch',
			fallback_steps: list('f', 2)
		});
		const result = map(
			[
				...list('s', 7),
				repeat(list('body', 9), { on_exhausted: 'steps' }, list('else', 2)),
				...list('t', 4),
				router,
				step('end')
			],
			{ columns }
		);
		expect(overlaps(result)).toEqual([]);
	});
});

describe('repeat block', () => {
	const frame = (result: ReturnType<typeof map>) => result.box('loop');

	it('frames its steps, ends each round at the right and leaves through two exits', () => {
		const result = map([...list('s', 3), repeat(list('b', 8)), step('next'), step('last')]);
		expect(result.rows.slice(1)).toEqual(
			expect.arrayContaining([
				['b4', 'b3', 'b2', 'b1'],
				['b5', 'b6', 'b7', 'b8', 'next']
			])
		);
		for (const id of ['b1', 'b4', 'b8']) {
			expect(result.nodes.find((node) => node.id === id)?.parent).toBe('loop');
			expect(result.box(id).x).toBeGreaterThan(frame(result).x);
			expect(result.box(id).y + 76).toBeLessThan(frame(result).y + frame(result).height);
		}
		expect(result.box('next').x).toBeGreaterThan(frame(result).x + frame(result).width);
		expect(result.wires.filter((wire) => wire.target === 'next')).toMatchObject([
			{ from: 'b8', source: 'loop', label: 'Passed', add: { id: 'loop', port: 'after' } },
			{ from: 'b8', source: 'loop', label: 'Out of rounds', add: undefined }
		]);
		expect(result.wire('loop:again')).toMatchObject({ from: 'b8', to: 'b1', tone: 'again' });
		expect(result.wire('s3:after:loop')).toMatchObject({ to: 'b1', add: { id: 's3' } });
	});

	it('uses the free space beside the frame for the steps after it', () => {
		const result = map([
			...list('s', 4),
			repeat(list('b', 8)),
			step('one'),
			step('two'),
			step('three')
		]);
		expect(result.box('two').x).toBe(result.box('one').x);
		expect(result.box('two').y).toBeLessThan(result.box('one').y);
		expect(result.box('three').y).toBeLessThan(result.box('two').y);
		expect(overlaps(result)).toEqual([]);
	});

	it('says when running out of rounds stops the run', () => {
		const result = map([repeat(list('b', 2), { on_exhausted: 'stop' })]);
		expect(result.nodes.filter((node) => node.kind === 'end').map((node) => node.label)).toEqual([
			'End run',
			'Stop run'
		]);
	});

	it('folds to one card and keeps both exits', () => {
		const result = map([repeat(list('b', 8)), step('next')], { folds: { loop: true } });
		expect(result.nodes.map((node) => node.id)).toEqual(['source', 'loop', 'next']);
		expect(result.nodes[1]).toMatchObject({ kind: 'step', fold: { id: 'loop', folded: true } });
		expect(result.wires.map((wire) => wire.label)).toEqual([undefined, 'Passed', 'Out of rounds']);
	});

	it('has room for a first step', () => {
		const result = map([repeat([])]);
		expect(frame(result).width).toBeGreaterThan(200);
		expect(result.wire('source:after:loop')).toMatchObject({ to: 'loop' });
	});
});

describe('web requests in a row', () => {
	const steps = [...list('get', 3, 'http_request'), step('parse')];

	it('folds three or more into one card that adds after its last step', () => {
		const result = map(steps);
		expect(result.nodes.map((node) => node.id)).toEqual(['source', 'group:get1', 'parse']);
		expect(result.nodes[1]).toMatchObject({ steps: ['get1', 'get2', 'get3'] });
		expect(result.wire('get3:after:parse')).toMatchObject({
			source: 'get3',
			from: 'group:get1',
			add: { id: 'get3', port: 'after' }
		});
		expect(map(steps.slice(1)).nodes).toHaveLength(4);
	});

	it('shows every step when opened', () => {
		const result = map(steps, { folds: { 'group:get1': false } });
		expect(result.nodes.map((node) => node.id)).toEqual([
			'source',
			'get1',
			'get2',
			'get3',
			'parse'
		]);
		expect(result.nodes[1].fold).toEqual({ id: 'group:get1', folded: false });
	});
});

describe('hand-placed steps', () => {
	it('moves a step from its place, and a block with everything in it', () => {
		const steps = [repeat(list('b', 2)), step('next')];
		const start = map(steps);
		const moved = map(steps, { offsets: { b1: { x: 0, y: -40 }, loop: { x: 30, y: 10 } } });
		expect(moved.box('b2')).toEqual({
			...start.box('b2'),
			x: start.box('b2').x + 30,
			y: start.box('b2').y + 10
		});
		expect(moved.box('b1').y).toBe(start.box('b1').y - 30);
		expect(moved.box('loop').y).toBe(start.box('loop').y - 30);
		expect(moved.box('next')).toEqual(start.box('next'));
	});
});

it('offers a place for the next step only where nothing follows', () => {
	const result = map(list('s', 2));
	expect(result.nodes.filter((node) => node.last).map((node) => node.id)).toEqual(['s2']);
	expect(map([]).nodes[0].last).toBe(true);
});

it('sends both paths of a condition down side by side when there is one column', () => {
	const steps = [step('check', 'condition', { then: [step('go')], else: [] })];
	const { nodes, wires } = canvasMap(
		{ schema: 1, source: { kind: 'manual' }, steps },
		{ columns: 1, folds: {}, offsets: {} }
	);
	const find = (id: string) => nodes.find((node) => node.id === id)!.box;
	const end = find('end:check:else');
	const yes = wires.find((wire) => wire.target === 'go')!;
	expect(end.x + end.width).toBeLessThan(CARD.width / 2 + yes.shift - 22);
	expect(find('go').y).toBeGreaterThan(end.y + end.height);
});

const branch = (yes: Step[], no: Step[], id = 'check') =>
	step(id, 'condition', { then: yes, else: no });
const router = (paths: Step[][], more: Partial<Step> = {}) =>
	step('sort', 'ai_router', {
		routes: paths.map((steps, i) => ({ id: `r${i}`, label: `R${i}`, description: '', steps })),
		fallback: 'skip',
		...more
	});
const next = step('next');
const workflows = {
	'one step on each path': [branch(list('y', 1), list('n', 1)), next],
	'long paths': [branch(list('y', 4), list('n', 5)), next],
	'a path without steps': [branch([], list('n', 3)), next],
	'no steps on any path': [step('s'), branch([], []), next],
	'both paths at the end': [branch(list('y', 2), list('n', 2))],
	'one path at the end': [branch(list('y', 3), [])],
	'a branch in a branch': [
		branch([branch(list('a', 2), list('b', 1), 'inner')], list('n', 2)),
		next
	],
	'an empty branch in a branch': [branch([step('y'), branch([], [], 'inner')], list('n', 2)), next],
	'an empty branch after two steps': [
		branch([...list('y', 2), branch([], [], 'inner')], list('n', 1)),
		next
	],
	'a branch first at the end': [branch([branch(list('a', 2), list('b', 1), 'inner')], [])],
	'routes without steps': [step('s'), router([[], [], []]), next],
	'some routes with steps': [router([list('a', 2), [], list('b', 1)]), next],
	'a route for the rest': [
		router([list('a', 1), []], { fallback: 'fallback_branch', fallback_steps: list('f', 2) }),
		next
	],
	'one route': [router([[]]), next],
	'a branch in a block': [repeat([branch(list('y', 2), list('n', 1)), step('b')]), next]
};

/** The lines as drawn, with the cards they must stay away from. */
function drawn({ nodes, box, wires }: ReturnType<typeof map>) {
	return wires.map((wire) => {
		const from = box(wire.from);
		const y = from.y + routerHeader + (wire.row ?? 0) * routeHeight;
		const outside = nodes.find((node) => node.id === wire.from)?.parent;
		const inside = nodes.find((node) => node.id === wire.to)?.parent;
		const path = wirePath(from, box(wire.to), wire, {
			frame: nodes.find((node) => node.id === wire.source)?.box,
			around: inside && inside !== outside ? box(inside) : undefined,
			row: wire.row === undefined ? undefined : { ...from, y, height: routeHeight }
		});
		const others = nodes.filter(
			(node) => node.kind !== 'repeat' && node.id !== wire.from && node.id !== wire.to
		);
		return { id: wire.id, add: wire.add, path, others };
	});
}
const touches = (a: Point, b: Point, { x, y, width, height }: Box, room: number) =>
	Math.min(a.x, b.x) < x + width + room &&
	Math.max(a.x, b.x) > x - room &&
	Math.min(a.y, b.y) < y + height + room &&
	Math.max(a.y, b.y) > y - room;

describe.each(Object.entries(workflows))('lines with %s', (_, steps) => {
	it.each([1, 2, 3, 4, 6])('never cross a card or hide a button with %i columns', (columns) => {
		const result = map(steps, { columns });
		expect(overlaps(result)).toEqual([]);
		const wires = drawn(result);
		const crossed = wires.flatMap(({ id, path, others }) =>
			others
				.filter(({ box }) =>
					path.points.slice(1).some((end, i) => touches(path.points[i], end, box, 0))
				)
				.map((node) => `${id} through ${node.id}`)
		);
		expect(crossed).toEqual([]);
		const buttons = wires.filter(({ add }) => add);
		const hidden = buttons.flatMap(({ id, path: { button } }, i) => [
			...result.nodes
				.filter((node) => node.kind !== 'repeat' && touches(button, button, node.box, 10))
				.map((node) => `${id} on ${node.id}`),
			...buttons
				.slice(i + 1)
				.filter(
					({ path }) =>
						Math.abs(path.button.x - button.x) < 40 && Math.abs(path.button.y - button.y) < 40
				)
				.map((other) => `${id} on ${other.id}`)
		]);
		expect(hidden).toEqual([]);
	});
});

it('leaves room for a tall card before a folded block', () => {
	const steps = [router([[], []]), repeat([step('fix')]), step('one'), step('two')];
	expect(overlaps(map(steps, { columns: 3, folds: { loop: true } }))).toEqual([]);
});
