import type { Box, Point, Wire } from './canvas-map';

export type Side = 'left' | 'right' | 'top' | 'bottom';

export type WirePath = {
	points: Point[];
	leaves: Side;
	enters: Side;
	/** Where a step can be added. */
	button: Point;
	label: Point & { align: 'center' | 'start' | 'end' };
};

/** Frames the line has to respect. */
type Frames = {
	/** Around both ends, for the way back to the first step. */
	frame?: Box;
	/** Around the target only, so the line bends before it. */
	around?: Box;
	/** The row of the first card the line starts at. */
	row?: Box;
};

const BEND = 28;
const LANE = 24;
const EDGE = 12;
/** Keeps lines apart that turn between the same rows, by a part of their shift. */
const TRACK = 1 / 7;
/** From an upright line to its label. */
const BESIDE = 26;
/** From this length a label fits on the line itself. */
const LONG = 160;

const middle = (box: Box): Point => ({ x: box.x + box.width / 2, y: box.y + box.height / 2 });
const right = (box: Box) => box.x + box.width;
const bottom = (box: Box) => box.y + box.height;

/** The line between two cards, wherever they are. */
export function wirePath(
	from: Box,
	to: Box,
	{ tone, shift, elbow, lane }: Pick<Wire, 'tone' | 'shift' | 'elbow' | 'lane'>,
	{ frame, around, row }: Frames = {}
): WirePath {
	if (tone === 'again') return wayBack(from, to, frame);
	const a = middle(from);
	const b = middle(to);
	if (lane !== undefined && to.y >= bottom(from))
		return besideCards(row ?? from, to, { shift, elbow, lane }, around);
	if (row && to.x >= right(from)) {
		const start = { x: right(row), y: middle(row).y };
		const bend = to.x - BEND;
		return described(
			[start, { x: bend, y: start.y }, { x: bend, y: b.y }, { x: to.x, y: b.y }],
			'right',
			'left'
		);
	}
	const level = from.y < bottom(to) && to.y < bottom(from);
	const forward = b.x >= a.x;
	if (level && (right(from) <= to.x || right(to) <= from.x)) {
		// Moved here by hand, a card may be too low for exits that were made for its width.
		const drop = Math.sign(shift) * Math.min(Math.abs(shift), from.height / 2 - EDGE);
		const start = { x: forward ? right(from) : from.x, y: a.y + drop };
		const end = { x: forward ? to.x : right(to), y: b.y + drop };
		// An ending is placed at its own exit already.
		if (Math.abs(start.y - b.y) < 1) end.y = b.y;
		const bend = (start.x + end.x) / 2;
		return described(
			start.y === end.y
				? [start, end]
				: [start, { x: bend, y: start.y }, { x: bend, y: end.y }, end],
			forward ? 'right' : 'left',
			forward ? 'left' : 'right'
		);
	}
	const down = b.y >= a.y;
	const start = { x: a.x + shift, y: down ? bottom(from) : from.y };
	const leaves = down ? 'bottom' : 'top';
	if (elbow && to.x > start.x)
		return described([start, { x: start.x, y: b.y }, { x: to.x, y: b.y }], leaves, 'left');
	const end = { x: b.x + shift, y: down ? to.y : bottom(to) };
	if (Math.abs(start.x - b.x) < 1) end.x = b.x;
	if (start.x === end.x)
		return described([start, end], leaves, down ? 'top' : 'bottom', shift < 0 ? 'end' : 'start');
	const outer = around ?? to;
	const track = shift * Math.sign(start.x - end.x) * TRACK;
	const bend = down ? outer.y - BEND + track : bottom(outer) + BEND - track;
	const y = down ? Math.max(bend, start.y) : Math.min(bend, start.y);
	return described(
		[start, { x: start.x, y }, { x: end.x, y }, end],
		leaves,
		down ? 'top' : 'bottom',
		shift < 0 ? 'end' : 'start'
	);
}

/** Goes down beside the cards between both ends. Its button and label stay on that part. */
function besideCards(
	from: Box,
	to: Box,
	{ shift, elbow, lane }: { shift: number; elbow: boolean; lane: number },
	around: Box = to
): WirePath {
	const back = lane < middle(from).x;
	const x = back ? Math.min(lane, from.x - EDGE) : Math.max(lane, right(from) + EDGE);
	const { y } = middle(from);
	const end = elbow ? { x: to.x, y: middle(to).y } : { x: middle(to).x + shift, y: to.y };
	const turn = elbow ? end.y : around.y - BEND + shift * Math.sign(x - end.x) * TRACK;
	const button = { x, y: (y + turn) / 2 };
	return {
		points: [
			{ x: back ? from.x : right(from), y },
			{ x, y },
			{ x, y: turn },
			...(elbow ? [end] : [{ x: end.x, y: turn }, end])
		],
		leaves: back ? 'left' : 'right',
		enters: elbow ? 'left' : 'top',
		button,
		label: { x: x + (back ? -BESIDE : BESIDE), y: button.y, align: back ? 'end' : 'start' }
	};
}

function wayBack(from: Box, to: Box, frame: Box = from): WirePath {
	const a = middle(from);
	const b = middle(to);
	if (Math.abs(a.y - b.y) < from.height / 2) {
		const single = Math.abs(a.x - b.x) < 1 ? from.width / 4 : 0;
		const y = Math.max(bottom(from), bottom(to)) + LANE;
		return described(
			[
				{ x: a.x + single, y: bottom(from) },
				{ x: a.x + single, y },
				{ x: b.x - single, y },
				{ x: b.x - single, y: bottom(to) }
			],
			'bottom',
			'bottom'
		);
	}
	const gap = from.y - bottom(to);
	if (Math.abs(a.x - b.x) < 1 && gap > 0 && gap < from.height * 1.5)
		return described(
			[
				{ x: a.x, y: from.y },
				{ x: b.x, y: bottom(to) }
			],
			'top',
			'bottom'
		);
	const left = to.x - frame.x <= right(frame) - right(to);
	const x = left ? frame.x + EDGE : right(frame) - EDGE;
	const y = bottom(from) + LANE;
	const path = described(
		[
			{ x: a.x, y: bottom(from) },
			{ x: a.x, y },
			{ x, y },
			{ x, y: b.y },
			{ x: left ? to.x : right(to), y: b.y }
		],
		'bottom',
		left ? 'left' : 'right'
	);
	// The upright part runs close to the cards.
	return { ...path, label: { x: (a.x + x) / 2, y, align: 'center' } };
}

/** `side` is where the label of an upright line goes. */
function described(
	points: Point[],
	leaves: Side,
	enters: Side,
	side: 'start' | 'end' = 'start'
): WirePath {
	const pieces = points.slice(1).map((end, i) => ({ start: points[i], end }));
	const length = ({ start, end }: (typeof pieces)[number]) =>
		Math.abs(end.x - start.x) + Math.abs(end.y - start.y);
	const { start, end } = pieces.reduce((best, piece) =>
		length(piece) > length(best) ? piece : best
	);
	const at = (part: number): Point => ({
		x: start.x + (end.x - start.x) * part,
		y: start.y + (end.y - start.y) * part
	});
	const flat = start.y === end.y;
	if (flat && Math.abs(end.x - start.x) >= LONG)
		return { points, leaves, enters, button: at(0.8), label: { ...at(0.42), align: 'center' } };
	const button = at(0.5);
	const label = flat
		? { x: button.x, y: button.y - 24, align: 'center' as const }
		: { x: button.x + (side === 'start' ? BESIDE : -BESIDE), y: button.y, align: side };
	return { points, leaves, enters, button, label };
}
