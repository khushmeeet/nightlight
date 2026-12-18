import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import Chess from './Chess.svelte';
import { frame, renderBoard, seats, state } from './testFrame.ts';

const start = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
const view = (fen: string, white = 0) => ({ fen, white, history: [] as string[] });
const players = seats('Mira Okafor', 'Theo Brandt');
const square = (name: string) => page.getByRole('button', { name, exact: true });

describe('Chess.svelte', () => {
	it('moves a piece by pressing it, then its square', async () => {
		const onmove = vi.fn();
		await renderBoard(Chess, {
			table: state(view(start), ['e2e3', 'e2e4', 'g1f3']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await square('e2, white pawn').click();
		await expect.element(square('e2, white pawn')).toHaveAttribute('aria-pressed', 'true');
		await square('e4').click();
		expect(onmove).toHaveBeenCalledWith('e2e4');
	});

	it('sends nothing for a square the piece can’t reach', async () => {
		const onmove = vi.fn();
		await renderBoard(Chess, {
			table: state(view(start), ['e2e3', 'e2e4', 'g1f3']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await square('e2, white pawn').click();
		for (const sq of ['e5', 'd3', 'f3', 'e1, white king']) await square(sq).click();
		expect(onmove).not.toHaveBeenCalled();
	});

	it('asks what a pawn becomes on the last rank', async () => {
		const onmove = vi.fn();
		await renderBoard(Chess, {
			table: state(view('3k4/4P3/8/8/8/8/8/4K3 w - - 0 1'), [
				'e7e8q',
				'e7e8r',
				'e7e8b',
				'e7e8n'
			]),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await square('e7, white pawn').click();
		await square('e8').click();
		const choice = page.getByRole('group', { name: 'Promote to' });
		await expect.element(choice).toBeVisible();
		expect(onmove).not.toHaveBeenCalled();

		await choice.getByRole('button', { name: 'Promote to knight' }).click();
		expect(onmove).toHaveBeenCalledWith('e7e8n');
	});

	it('ignores presses when it isn’t your move', async () => {
		const onmove = vi.fn();
		await renderBoard(Chess, {
			table: state(view(start), ['e2e4'], [1]),
			seats: players,
			me: 0,
			canMove: false,
			onmove,
			frame
		});

		await square('e2, white pawn').click();
		await expect.element(square('e2, white pawn')).toHaveAttribute('aria-pressed', 'false');
		await square('e4').click();
		expect(onmove).not.toHaveBeenCalled();
	});

	it('turns the board round for Black and lists the moves', async () => {
		await renderBoard(Chess, {
			table: {
				...state({ ...view(start, 0), history: ['e4', 'e5', 'Nf3'] }, [], [1]),
				lastMove: { seat: 0, move: 'g1f3', v: 1 }
			},
			seats: players,
			me: 1,
			canMove: false,
			onmove: vi.fn(),
			frame
		});

		await expect.element(page.getByRole('group', { name: 'Board, Black at the bottom' })).toBeVisible();
		// From Black's side, the bottom left corner is h8.
		const squares = page.getByRole('group', { name: /^Board/ }).getByRole('button');
		await expect.element(squares.nth(56)).toHaveAccessibleName('h8, black rook');
		await expect.element(page.getByText('Nf3')).toHaveAttribute('aria-current', 'step');
	});
});
