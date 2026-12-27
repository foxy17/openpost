import { CARD, type Box } from './canvas-map';

const PHONE = 640;
const MOST_COLUMNS = 8;
/** What one column takes at the size the cards usually have. */
const COLUMN = 226;
const MARGIN = { side: 24, top: 72, bottom: 72 };
/** Below this the names cannot be read. */
const READABLE = 0.6;

export function columnsFor(width: number): number {
	if (width < PHONE) return 1;
	return Math.max(2, Math.min(MOST_COLUMNS, Math.floor((width - MARGIN.side * 2) / COLUMN)));
}

/** All of the workflow, or its start when all of it would be too small to read. */
export function startView(bounds: Box, width: number, height: number) {
	const across = Math.min(1, (width - MARGIN.side * 2) / bounds.width);
	const all = Math.min(across, (height - MARGIN.top - MARGIN.bottom) / bounds.height);
	const zoom = all >= READABLE ? all : Math.max(READABLE, across);
	const spare = height - MARGIN.top - MARGIN.bottom - bounds.height * zoom;
	const wide = bounds.width * zoom > width - MARGIN.side * 2 + 1;
	return {
		zoom,
		x: wide ? MARGIN.side - bounds.x * zoom : (width - bounds.width * zoom) / 2 - bounds.x * zoom,
		y: MARGIN.top + Math.max(0, spare) / 2 - bounds.y * zoom
	};
}

/** Keeps room beside the cards for the buttons at their edges. */
export function boundsOf(boxes: Box[]): Box {
	const x = Math.min(0, ...boxes.map((box) => box.x));
	const y = Math.min(0, ...boxes.map((box) => box.y));
	return {
		x,
		y,
		width: Math.max(CARD.width, ...boxes.map((box) => box.x + box.width)) - x,
		height: Math.max(CARD.height, ...boxes.map((box) => box.y + box.height)) - y
	};
}
