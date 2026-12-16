import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import GinRummy from './GinRummy.svelte';
import { frame, seats, state } from './testFrame.ts';

const two = seats('Mira Okafor', 'Theo Brandt');

function view(phase: string) {
	const extra = phase === 'discard' ? ['3H'] : [];
	return {
		hand: ['3C', '4C', '5C', '9H', '9D', '9S', 'KD', '2H', '2S', 'AH', ...extra],
		best: {
			melds: [
				['3C', '4C', '5C'],
				['9H', '9D', '9S']
			],
			deadwood: ['AH', '2H', '2S', ...extra, 'KD']
		},
		counts: [10 + extra.length, 10],
		top: '7S',
		discards: 3,
		stock: 28,
		turn: 0,
		dealer: 1,
		phase,
		scores: [12, 30],
		won: [1, 2],
		target: 100
	};
}

describe('GinRummy.svelte', () => {
	it('splits your hand into its run, set and deadwood', async () => {
		await render(GinRummy, {
			table: state(view('draw'), ['draw:stock', 'draw:discard']),
			seats: two,
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});
		const hand = page.getByRole('group', { name: 'Your hand' });
		await expect
			.element(hand.getByRole('group', { name: 'Run' }).getByRole('button', { name: '4 of clubs' }))
			.toBeVisible();
		await expect
			.element(hand.getByRole('group', { name: 'Set' }).getByRole('button', { name: '9 of spades' }))
			.toBeVisible();
		await expect
			.element(
				hand.getByRole('group', { name: 'Deadwood · 15' }).getByRole('button', { name: 'king of diamonds' })
			)
			.toBeVisible();
	});

	it('draws from the stock or takes the discard', async () => {
		const onmove = vi.fn();
		await render(GinRummy, {
			table: state(view('draw'), ['draw:stock', 'draw:discard']),
			seats: two,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('button', { name: 'Draw from the stock' }).click();
		expect(onmove).toHaveBeenLastCalledWith('draw:stock');
		await page.getByRole('button', { name: 'Take the 7 of spades' }).click();
		expect(onmove).toHaveBeenLastCalledWith('draw:discard');
	});

	it('knocks with a discard', async () => {
		const onmove = vi.fn();
		await render(GinRummy, {
			table: state(view('discard'), ['discard:KD', 'discard:3H', 'knock:KD']),
			seats: two,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('button', { name: 'Knock', exact: true }).click();
		await expect.element(page.getByRole('button', { name: 'Cancel knock' })).toBeVisible();
		const kd = page.getByRole('group', { name: 'Your hand' }).getByRole('button', { name: 'king of diamonds' });
		await expect.element(kd).toHaveAttribute('aria-disabled', 'false');
		await page
			.getByRole('group', { name: 'Your hand' })
			.getByRole('button', { name: 'king of diamonds' })
			.click({ position: { x: 8, y: 20 } });
		expect(onmove).toHaveBeenCalledWith('knock:KD');
	});

	it('can’t knock above ten', async () => {
		await render(GinRummy, {
			table: state(view('discard'), ['discard:KD', 'discard:3H']),
			seats: two,
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});
		await expect.element(page.getByRole('button', { name: 'Knock · needs 10 or less' })).toBeDisabled();
	});
});
