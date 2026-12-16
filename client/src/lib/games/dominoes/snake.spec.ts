import { describe, expect, it } from 'vitest';
import { layout, square } from './snake.ts';

const line = ['6-3', '3-3', '3-1', '1-5', '5-5', '5-2', '2-4', '4-0', '0-6', '6-6', '6-2', '2-1', '1-1', '1-0'];
const right = (t: { x: number; upright: boolean }) => t.x + (t.upright ? square : 2 * square);

describe('layout', () => {
	it('keeps a short line on one row, centred, with its ends marked', () => {
		const s = layout(['4-2', '2-2', '2-6'], 600);
		expect(new Set(s.tiles.map((t) => t.y + (t.upright ? square : square / 2)))).toEqual(new Set([square]));
		expect(s.tiles[1].upright).toBe(true);
		const [start, end] = s.ends!;
		expect([start.value, end.value]).toEqual([4, 6]);
		expect(start.x - 0).toBeCloseTo(600 - (end.x + square), -1);
	});

	it('turns at the edge and runs back, staying inside the box', () => {
		const s = layout(line, 400);
		expect(s.tiles).toHaveLength(line.length);
		for (const t of s.tiles) {
			expect(t.x).toBeGreaterThanOrEqual(0);
			expect(right(t)).toBeLessThanOrEqual(400);
		}
		const rows = new Set(s.tiles.filter((t) => !t.upright).map((t) => t.y));
		expect(rows.size).toBeGreaterThan(1);
		// Running back, tiles are drawn turned round so the halves still meet.
		const back = s.tiles.filter((t) => t.y > s.tiles[0].y + 3 * square && !t.upright);
		for (const t of back) expect(`${t.b}-${t.a}`).toBe(line[t.index]);
		const [, end] = s.ends!;
		expect(end.value).toBe(0);
		expect(end.x).toBeGreaterThanOrEqual(0);
		expect(end.x + square).toBeLessThanOrEqual(400);
	});

	it('lays each tile next to the one before it', () => {
		const s = layout(line, 360);
		for (let i = 1; i < s.tiles.length; i++) {
			const [p, t] = [s.tiles[i - 1], s.tiles[i]];
			const touchX = Math.min(Math.abs(right(p) - t.x), Math.abs(right(t) - p.x), Math.abs(p.x - t.x), Math.abs(right(p) - right(t)));
			expect(touchX).toBeLessThanOrEqual(3);
		}
	});

	it('is empty without tiles', () => {
		expect(layout([], 300)).toEqual({ tiles: [], ends: null, height: 0 });
	});
});
