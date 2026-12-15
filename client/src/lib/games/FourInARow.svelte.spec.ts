import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import FourInARow from './FourInARow.svelte';
import { frame, seats, state } from './testFrame.ts';

const empty = () => Array.from({ length: 6 }, () => Array<number>(7).fill(0));

describe('FourInARow.svelte', () => {
	it('drops a disc in a column that has room', async () => {
		const cells = empty();
		// Column 1 is full.
		for (let r = 0; r < 6; r++) cells[r][0] = (r % 2) + 1;
		const onmove = vi.fn();
		await render(FourInARow, {
			table: state({ cells, turn: 0, over: false, winner: -1 }, ['1', '2', '3', '4', '5', '6']),
			seats: seats('Mira Okafor', 'Theo Brandt'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(page.getByRole('button', { name: 'Drop in column 1' })).toBeDisabled();
		await page.getByRole('button', { name: 'Drop in column 4' }).click();
		expect(onmove).toHaveBeenCalledWith('3');
	});

	it('lets nothing drop when it isn’t your move', async () => {
		await render(FourInARow, {
			table: state({ cells: empty(), turn: 1, over: false, winner: -1 }, [], [1]),
			seats: seats('Mira Okafor', 'Theo Brandt'),
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});

		await expect.element(page.getByRole('button', { name: 'Drop in column 4' })).toBeDisabled();
	});
});
