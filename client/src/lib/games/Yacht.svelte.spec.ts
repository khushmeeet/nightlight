import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Yacht from './Yacht.svelte';
import { frame, seats, state } from './testFrame.ts';

const card = { boxes: {}, upper: 0, bonus: 0, yachtBonus: 0, total: 0 };
const players = seats('Mira Okafor', 'Theo Brandt');

describe('Yacht.svelte', () => {
	it('keeps the pressed dice and rolls the rest', async () => {
		const onmove = vi.fn();
		await render(Yacht, {
			table: state(
				{ turn: 0, dice: [3, 3, 5, 2, 3], rolls: 1, cards: [card, card], scores: { threes: 9 } },
				['roll', 'roll:01', 'roll:014', 'score:threes']
			),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(page.getByRole('button', { name: 'Roll all' })).toBeVisible();
		await page.getByRole('button', { name: 'Die 5: 3' }).click();
		await page.getByRole('button', { name: 'Die 1: 3' }).click();
		await expect.element(page.getByRole('button', { name: 'Die 1: 3, kept' })).toHaveAttribute(
			'aria-pressed',
			'true'
		);
		await page.getByRole('button', { name: 'Die 2: 3' }).click();
		await page.getByRole('button', { name: 'Roll 2' }).click();
		expect(onmove).toHaveBeenCalledWith('roll:014');
	});

	it('scores the dice in an open box', async () => {
		const onmove = vi.fn();
		await render(Yacht, {
			table: state(
				{ turn: 0, dice: [3, 3, 5, 2, 3], rolls: 3, cards: [card, card], scores: { threes: 9 } },
				['score:threes']
			),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		// No rolls left: the dice can't be kept, only scored.
		await expect.element(page.getByRole('button', { name: 'Die 1: 3' })).toBeDisabled();
		await page.getByRole('button', { name: 'Score 9 in Threes' }).click();
		expect(onmove).toHaveBeenCalledWith('score:threes');
	});
});
