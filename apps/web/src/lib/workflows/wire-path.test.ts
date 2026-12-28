import { expect, it } from 'vitest';
import { wirePath } from './wire-path';

const card = (x: number, y: number) => ({ x, y, width: 200, height: 80 });
const plain = { tone: 'plain' as const, shift: 0, elbow: false };

it('joins the facing sides of two cards in one row, in either direction', () => {
	expect(wirePath(card(0, 0), card(260, 0), plain)).toMatchObject({
		points: [
			{ x: 200, y: 40 },
			{ x: 260, y: 40 }
		],
		leaves: 'right',
		enters: 'left',
		button: { x: 230, y: 40 }
	});
	expect(wirePath(card(260, 0), card(0, 0), plain)).toMatchObject({
		leaves: 'left',
		enters: 'right'
	});
});

it('goes straight down to the next row and bends just above it otherwise', () => {
	expect(wirePath(card(0, 0), card(0, 140), plain).points).toHaveLength(2);
	expect(wirePath(card(300, 0), card(0, 140), plain).points).toEqual([
		{ x: 400, y: 80 },
		{ x: 400, y: 112 },
		{ x: 100, y: 112 },
		{ x: 100, y: 140 }
	]);
});

it('bends above the frame when the first step is inside it', () => {
	const frame = { x: -24, y: 140, width: 900, height: 300 };
	const { points } = wirePath(card(300, 0), card(0, 200), plain, { around: frame });
	expect(points[1].y).toBe(112);
});

it('leaves a branch downwards and enters its lower path from the side', () => {
	expect(wirePath(card(0, 0), card(260, 140), { ...plain, elbow: true })).toMatchObject({
		points: [
			{ x: 100, y: 80 },
			{ x: 100, y: 180 },
			{ x: 260, y: 180 }
		],
		leaves: 'bottom',
		enters: 'left'
	});
});

it('keeps the two exits of a block apart, with room for their labels', () => {
	const passed = wirePath(card(0, 0), card(500, 0), { ...plain, shift: -15 });
	expect(passed.points.map((point) => point.y)).toEqual([25, 25]);
	expect(passed.label?.x).toBeLessThan(passed.button.x);
	expect(passed.label?.y).toBe(25);
});

it('brings a round back to its first step', () => {
	const again = { ...plain, tone: 'again' as const };
	const frame = { x: -24, y: -60, width: 800, height: 400 };
	// One row: under it. Two rows: straight up. More: around the side.
	expect(wirePath(card(520, 0), card(0, 0), again, { frame }).points).toEqual([
		{ x: 620, y: 80 },
		{ x: 620, y: 104 },
		{ x: 100, y: 104 },
		{ x: 100, y: 80 }
	]);
	expect(wirePath(card(520, 140), card(520, 0), again, { frame }).points).toEqual([
		{ x: 620, y: 140 },
		{ x: 620, y: 80 }
	]);
	expect(wirePath(card(520, 280), card(0, 0), again, { frame }).points).toEqual([
		{ x: 620, y: 360 },
		{ x: 620, y: 384 },
		{ x: -12, y: 384 },
		{ x: -12, y: 40 },
		{ x: 0, y: 40 }
	]);
	expect(wirePath(card(0, 0), card(0, 0), again, { frame }).points).toHaveLength(4);
});
