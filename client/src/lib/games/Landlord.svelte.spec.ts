import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import Landlord from './Landlord.svelte';
import { frame, renderBoard, seats, state } from './testFrame.ts';

const players = seats('Mira Okafor', 'Ana Lima', 'Raj Kumar');

function player(pos: number, cash = 1500) {
	return {
		pos,
		cash,
		inJail: false,
		jailTries: 0,
		jailCards: [],
		bankrupt: false
	};
}

function view(extra: Record<string, unknown> = {}) {
	const owner = Array(40).fill(-1);
	owner[1] = 0;
	owner[3] = 0;
	owner[24] = 1;
	return {
		limit: 0,
		trading: true,
		players: [player(19, 1240), player(24, 1610), player(5, 880)],
		worth: [0, 0, 0],
		owner,
		houses: Array(40).fill(0),
		mortgaged: Array(40).fill(false),
		turn: 0,
		phase: 'roll',
		dice: [3, 4],
		again: false,
		lap: 6,
		log: ['@1 bought Guild Hall for $240.'],
		canOffer: true,
		...extra
	};
}

const panel = () => page.getByRole('complementary');

describe('Landlord.svelte', () => {
	it('buys the street you land on, or puts it up for auction', async () => {
		const onmove = vi.fn();
		await renderBoard(Landlord, {
			table: state(view({ phase: 'buy', canOffer: false }), ['buy', 'auction']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(panel().getByText('Saffron Rise').first()).toBeVisible();
		await panel().getByRole('button', { name: 'Buy for $200' }).click();
		expect(onmove).toHaveBeenLastCalledWith('buy');
		await panel().getByRole('button', { name: 'Auction' }).click();
		expect(onmove).toHaveBeenLastCalledWith('auction');
	});

	it('bids in an auction', async () => {
		const onmove = vi.fn();
		const auction = {
			square: 19,
			high: 120,
			bidder: 1,
			turn: 0,
			in: [true, true, true]
		};
		await renderBoard(Landlord, {
			table: state(view({ phase: 'auction', auction, canOffer: false }), [
				'bid:130',
				'bid:170',
				'bid:220',
				'pass'
			]),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(panel().getByText('High bid $120 by Ana')).toBeVisible();
		await panel().getByRole('button', { name: 'Bid $170' }).click();
		expect(onmove).toHaveBeenLastCalledWith('bid:170');
	});

	it('shows a deed when its square is pressed, and builds on it', async () => {
		const onmove = vi.fn();
		await renderBoard(Landlord, {
			table: state(view(), ['roll', 'build:1', 'build:3', 'mortgage:1', 'mortgage:3']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: 'Mill Lane, yours' }).click();
		await expect.element(panel().getByText('House cost')).toBeVisible();
		await panel().getByRole('button', { name: 'Build a house ($50)' }).click();
		expect(onmove).toHaveBeenLastCalledWith('build:1');
		await panel().getByRole('button', { name: 'Roll dice' }).click();
		expect(onmove).toHaveBeenLastCalledWith('roll');
	});

	it('proposes a trade', async () => {
		const onmove = vi.fn();
		await renderBoard(Landlord, {
			table: state(view(), ['roll']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await panel().getByRole('button', { name: 'Propose a trade' }).click();
		await panel().getByRole('checkbox', { name: 'Mill Lane' }).click();
		await panel().getByRole('checkbox', { name: 'Guild Hall' }).click();
		await panel().getByRole('spinbutton', { name: 'Cash you give' }).fill('50');
		await panel().getByRole('button', { name: 'Send offer' }).click();
		expect(onmove).toHaveBeenCalledWith('offer:1:50:1:0:24');
	});

	it('answers a trade offered to you', async () => {
		const onmove = vi.fn();
		const offer = {
			from: 1,
			to: 0,
			giveCash: 100,
			give: [24],
			getCash: 0,
			get: [3]
		};
		await renderBoard(Landlord, {
			table: state(view({ phase: 'trade', turn: 1, offer, canOffer: false }), ['accept', 'reject']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(panel().getByText('Ana offers you')).toBeVisible();
		await panel().getByRole('button', { name: 'Accept' }).click();
		expect(onmove).toHaveBeenCalledWith('accept');
	});

	it('asks before going bankrupt, which takes you out of the game', async () => {
		const onmove = vi.fn();
		const debt = { amount: 400, to: 1, thenMove: false };
		await renderBoard(Landlord, {
			table: state(view({ phase: 'debt', debt, canOffer: false }), ['bankrupt']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await panel().getByRole('button', { name: 'Go bankrupt' }).click();
		const dialog = page.getByRole('dialog', { name: 'Go bankrupt?' });
		await expect.element(dialog).toBeVisible();
		expect(dialog.element().textContent).toContain('Ana takes your cash and deeds');
		await dialog.getByRole('button', { name: 'Keep playing' }).click();
		await expect.element(dialog).not.toBeInTheDocument();
		expect(onmove).not.toHaveBeenCalled();

		await panel().getByRole('button', { name: 'Go bankrupt' }).click();
		await page.getByRole('dialog').getByRole('button', { name: 'Go bankrupt' }).click();
		expect(onmove).toHaveBeenCalledWith('bankrupt');
	});
});
