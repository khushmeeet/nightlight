import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Poker from './Poker.svelte';
import { frame, seats, state } from './testFrame.ts';

const view = {
	hole: ['AS', 'KS'],
	board: ['2H', '7S', 'QS'],
	round: 'flop',
	stacks: [960, 900, 980],
	bets: [0, 40, 0],
	pot: 120,
	folded: [false, false, false],
	allIn: [false, false, false],
	out: [false, false, false],
	dealer: 2,
	small: 0,
	big: 1,
	blind: 20,
	current: 40,
	turn: 0,
	handNo: 3,
	every: 10,
	strength: 'High card'
};
const players = seats('Mira Okafor', 'Theo Brandt', 'Ana Lima');

describe('Poker.svelte', () => {
	it('calls, raises and folds from the bar under the table', async () => {
		const onmove = vi.fn();
		await render(Poker, {
			table: state(view, ['fold', 'call', 'raise:80', 'raise:200', 'raise:960']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		const bar = page.getByRole('group', { name: 'Your action' });
		await bar.getByRole('button', { name: 'Call 40' }).click();
		expect(onmove).toHaveBeenLastCalledWith('call');

		// The smallest raise is picked until another is.
		await bar.getByRole('button', { name: 'Raise to 80' }).click();
		expect(onmove).toHaveBeenLastCalledWith('raise:80');

		// Half the pot isn't on offer here.
		await expect.element(bar.getByRole('button', { name: 'Half pot' })).toBeDisabled();
		await bar.getByRole('button', { name: 'Pot', exact: true }).click();
		await bar.getByRole('button', { name: 'Raise to 200' }).click();
		expect(onmove).toHaveBeenLastCalledWith('raise:200');

		await bar.getByRole('button', { name: 'All in', exact: true }).click();
		await bar.getByRole('button', { name: 'All in · 960' }).click();
		expect(onmove).toHaveBeenLastCalledWith('raise:960');

		await bar.getByRole('button', { name: 'Fold' }).click();
		expect(onmove).toHaveBeenLastCalledWith('fold');
	});

	it('seats the others round the table, and waits when it isn’t your turn', async () => {
		// Phones leave out the others' face-down cards.
		await page.viewport(1100, 800);
		await render(Poker, {
			table: state({ ...view, turn: 1 }, [], [1]),
			seats: players,
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});
		await expect.element(page.getByRole('img', { name: 'Theo holds two cards' })).toBeVisible();
		await expect.element(page.getByRole('img', { name: 'Dealer' })).toBeVisible();
		await expect.element(page.getByText('The flop · Theo to act')).toBeVisible();
		const bar = page.getByRole('group', { name: 'Your action' });
		await expect.element(bar.getByRole('button', { name: 'Fold' })).toBeDisabled();
		await expect.element(bar.getByRole('button', { name: 'Raise', exact: true })).toBeDisabled();
	});
});
