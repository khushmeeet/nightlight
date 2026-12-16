import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Spades from './Spades.svelte';
import { frame, seats, state } from './testFrame.ts';

const players = seats('Mira Okafor', 'Raj Kumar', 'Ana Lima', 'Theo Brandt');

function view(phase: string, trick: { seat: number; card: string }[] = [], over = {}) {
	return {
		hand: ['2C', '9C', 'KH', '5H', 'AS'],
		counts: [5, 5, 5, 5],
		phase,
		dealer: 3,
		bids: phase === 'bid' ? [-1, 4, 3, 2] : [3, 3, 4, 2],
		tricks: [1, 1, 2, 1],
		trick,
		turn: 0,
		broken: false,
		scores: [212, 168],
		bags: [4, 7],
		history: [],
		target: 500,
		...over
	};
}

describe('Spades.svelte', () => {
	it('picks a bid, then confirms it', async () => {
		const onmove = vi.fn();
		const legal = Array.from({ length: 14 }, (_, i) => `bid:${i}`);
		await render(Spades, {
			table: state(view('bid'), legal),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		const box = page.getByRole('group', { name: 'Your bid' });
		await expect.element(box.getByText('Ana bid 3 · Raj bid 4 · Theo bid 2')).toBeVisible();
		const confirm = box.getByRole('button', { name: 'Pick a bid' });
		await expect.element(confirm).toBeDisabled();

		await box.getByRole('button', { name: '4', exact: true }).click();
		await expect.element(box.getByText('You and Ana: 7 tricks')).toBeVisible();
		await box.getByRole('button', { name: 'Nil' }).click();
		await box.getByRole('button', { name: 'Bid nil' }).click();
		expect(onmove).toHaveBeenCalledWith('bid:0');
	});

	it('shows each seat’s tricks out of its bid', async () => {
		await render(Spades, {
			table: state(view('play'), [], [1]),
			seats: players,
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});
		await expect.element(page.getByRole('img', { name: 'Ana: 2 tricks of 4 bid' })).toBeVisible();
		await expect.element(page.getByRole('img', { name: 'You: 1 trick of 3 bid' })).toBeVisible();
		await expect.element(page.getByText('Your partner')).toBeVisible();
	});

	it('follows suit, and says who is winning the trick', async () => {
		const onmove = vi.fn();
		const v = view('play', [
			{ seat: 1, card: '6H' },
			{ seat: 2, card: 'JH' },
			{ seat: 3, card: '9H' }
		]);
		await render(Spades, {
			table: state(v, ['KH', '5H']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await expect.element(page.getByText('Raj led hearts · Ana is winning it')).toBeVisible();
		await expect
			.element(page.getByTestId('hint'))
			.toMatchTextContent(/Ana is winning the trick, so a low heart keeps it with your team\./);
		const hand = page.getByRole('group', { name: 'Your hand' });
		await hand.getByRole('button', { name: '2 of clubs' }).click({ force: true });
		expect(onmove).not.toHaveBeenCalled();
		await hand.getByRole('button', { name: '5 of hearts' }).click({ position: { x: 8, y: 20 } });
		expect(onmove).toHaveBeenCalledWith('5H');
	});

	it('shows the last trick between tricks, but not the last hand’s at a new hand', async () => {
		const lastTrick = [
			{ seat: 3, card: '4D' },
			{ seat: 0, card: 'QD' },
			{ seat: 1, card: '2S' },
			{ seat: 2, card: '7D' }
		];
		const between = await render(Spades, {
			table: state(view('play', [], { lastTrick, turn: 1 }), [], [1]),
			seats: players,
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});
		await expect.element(page.getByText('Raj took the trick')).toBeVisible();
		await expect.element(page.getByText('Raj trumped it with the 2')).toBeVisible();
		await between.unmount();

		// A new hand: no tricks taken yet, and the server still holds the
		// previous hand's last trick.
		await render(Spades, {
			table: state(view('play', [], { lastTrick, tricks: [0, 0, 0, 0] }), ['2C', '9C', 'KH', '5H']),
			seats: players,
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});
		await expect.element(page.getByText('Your lead')).toBeVisible();
		await expect.element(page.getByText('Raj took the trick')).not.toBeInTheDocument();
		await expect
			.element(page.getByRole('group', { name: 'Trick' }).getByRole('img', { name: 'Raj: 2 of spades' }))
			.not.toBeInTheDocument();
		await expect.element(page.getByRole('heading', { name: 'Last trick' })).not.toBeInTheDocument();
	});
});
