import { describe, expect, it } from 'vitest';
import { homeColumns, track } from './ludo.ts';

describe('track', () => {
	it('has the server’s 52 squares, each once', () => {
		expect(track).toHaveLength(52);
		expect(new Set(track.map(([r, c]) => `${r},${c}`)).size).toBe(52);
	});

	it('steps to a touching square each time, all the way round', () => {
		// Diagonal where an arm meets the next, cutting round the centre.
		track.forEach(([r, c], i) => {
			const [nr, nc] = track[(i + 1) % track.length];
			expect(Math.max(Math.abs(nr - r), Math.abs(nc - c)), `square ${i} to ${i + 1}`).toBe(1);
		});
	});

	it('puts each quarter’s start thirteen squares after the last', () => {
		// Bottom left, then top left, top right and bottom right.
		expect([0, 13, 26, 39].map((i) => track[i])).toEqual([
			[13, 6],
			[6, 1],
			[1, 8],
			[8, 13]
		]);
	});

	it('moves a token three squares round the corner, not four', () => {
		// Square 10 is the end of the bottom-left arm; a roll of 3 turns the
		// corner and lands on the next quarter's start.
		expect(track[10]).toEqual([8, 0]);
		expect(track[13]).toEqual([6, 1]);
	});
});

describe('homeColumns', () => {
	it('leads in from beside each start towards the centre', () => {
		expect(homeColumns[0]).toEqual([
			[13, 7],
			[12, 7],
			[11, 7],
			[10, 7],
			[9, 7]
		]);
	});
});
