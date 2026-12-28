import { expect, it } from 'vitest';
import { columnsFor, startView } from './canvas-viewport';

it('uses the width there is, one column on a phone', () => {
	expect([390, 1024, 1440, 1920, 3840].map(columnsFor)).toEqual([1, 4, 6, 8, 8]);
});

it('shows the whole workflow when it stays readable', () => {
	const { zoom, x } = startView({ x: 0, y: 0, width: 1500, height: 600 }, 1440, 840);
	expect(zoom).toBeCloseTo(0.93, 2);
	expect(x).toBeCloseTo((1440 - 1500 * zoom) / 2);
});

it('starts at the top when all of it would be too small to read', () => {
	const { zoom, y } = startView({ x: 0, y: 0, width: 208, height: 5000 }, 390, 700);
	expect(zoom).toBe(1);
	expect(y).toBe(72);
});

it('never enlarges a short workflow', () => {
	expect(startView({ x: 0, y: 0, width: 200, height: 80 }, 1440, 840).zoom).toBe(1);
});
