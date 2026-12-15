import { createRawSnippet } from 'svelte';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import type { GameState } from '../live.svelte.ts';
import Checkers from './Checkers.svelte';
import type { Frame } from './types.ts';

/** The table's shared side panel pieces, as empty sections. */
const frame: Frame = {
	status: createRawSnippet(() => ({ render: () => '<div></div>' })),
	actions: createRawSnippet(() => ({ render: () => '<div></div>' })),
	info: createRawSnippet(() => ({ render: () => '<div></div>' })),
	clocks: [null, null]
};

interface View {
	board: string;
	turn: number;
	over: boolean;
	winner: number;
}

/** A board with pieces on the given squares (1–32) and nothing else. */
function board(pieces: Record<number, string>): string {
	return Array.from({ length: 32 }, (_, i) => pieces[i + 1] ?? '.').join('');
}

function state(view: View, legal: string[]): GameState<View> {
	return { v: 1, phase: 'playing', seat: 0, seats: [], view, toMove: [0], legal };
}

describe('Checkers.svelte', () => {
	it('asks which pieces to take when two jumps end on the same square', async () => {
		// A dark king on 10 can reach 26 over 15 and 23, or over 14 and 22.
		const view = {
			board: board({ 10: 'B', 14: 'w', 15: 'w', 22: 'w', 23: 'w' }),
			turn: 0,
			over: false,
			winner: -1
		};
		const onmove = vi.fn();
		await render(Checkers, {
			table: state(view, ['10x19x26', '10x17x26']),
			seats: [],
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: /^Square 10,/ }).click();
		await page.getByRole('button', { name: /^Square 26,/ }).click();
		const choice = page.getByRole('group', { name: 'Choose which pieces to take' });
		await expect.element(choice).toBeVisible();
		expect(onmove).not.toHaveBeenCalled();

		await choice.getByRole('button', { name: '14, 22' }).click();
		expect(onmove).toHaveBeenCalledWith('10x17x26');
	});

	it('plays a move with only one way there at once', async () => {
		const view = { board: board({ 10: 'b', 15: 'w' }), turn: 0, over: false, winner: -1 };
		const onmove = vi.fn();
		await render(Checkers, { table: state(view, ['10x19']), seats: [], me: 0, canMove: true, onmove, frame });

		await page.getByRole('button', { name: /^Square 10,/ }).click();
		await page.getByRole('button', { name: /^Square 19,/ }).click();
		expect(onmove).toHaveBeenCalledWith('10x19');
	});
});
