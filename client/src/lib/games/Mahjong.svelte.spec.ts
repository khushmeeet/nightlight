import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import '../../app.css';
import Mahjong from './Mahjong.svelte';
import type { Outcome, Player, View } from './mahjong/view.ts';
import { frame, seats, state } from './testFrame.ts';

const player = (wind: string, over: Partial<Player> = {}): Player => ({
	wind,
	points: 25000,
	tiles: 13,
	melds: [],
	discards: [],
	...over
});

function view(over: Partial<View> = {}): View {
	return {
		phase: 'discard',
		length: 'east',
		round: 'East 2',
		roundWind: 'wE',
		dealer: 0,
		honba: 1,
		sticks: 0,
		wall: 52,
		indicators: ['p4'],
		turn: 0,
		players: [
			player('wE', { drawn: true, discards: [{ tile: 'wN' }, { tile: 'dW' }] }),
			player('wS', { discards: [{ tile: 's9' }] }),
			player('wW'),
			player('wN')
		],
		hand: ['m2', 'm3', 'm4', 'p5', 'p6', 'p7', 'p7', 's3', 's4', 'wE', 'wE', 'dR', 's9'],
		drawn: 'p8',
		waits: [],
		...over
	};
}

const table = seats('Mo Osei', 'Ana Lopes', 'Raj Kumar', 'Theo Baker');

describe('Mahjong.svelte', () => {
	it('discards a tile from the hand and shows the dora', async () => {
		const onmove = vi.fn();
		await render(Mahjong, {
			table: state(view(), ['d:m2', 'd:p8', 'd:dR']),
			seats: table,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await expect.element(page.getByTestId('hint')).toMatchTextContent(/You drew the 8 of dots/);
		// Only legal discards are buttons.
		await expect
			.element(page.getByRole('button', { name: 'Discard 3 of characters' }))
			.not.toBeInTheDocument();
		await page.getByRole('button', { name: 'Discard Red dragon' }).click();
		expect(onmove).toHaveBeenCalledWith('d:dR');
		await expect.element(page.getByText('Bonus tile: 5 of dots')).toBeVisible();
		await expect.element(page.getByText('52 tiles left')).toBeVisible();
		await expect
			.element(
				page
					.getByRole('group', { name: 'Ana’s discards' })
					.getByRole('img', { name: '9 of bamboo' })
			)
			.toBeVisible();
		await expect.element(page.getByRole('img', { name: 'Raj has 13 tiles' })).toBeVisible();
	});

	it('declares riichi with the chosen discard', async () => {
		const onmove = vi.fn();
		await render(Mahjong, {
			table: state(view(), ['riichi:p8', 'riichi:dR', 'd:p8', 'd:dR', 'd:m2']),
			seats: table,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('button', { name: 'Declare riichi' }).click();
		await expect
			.element(page.getByRole('button', { name: 'Declare riichi' }))
			.toHaveAttribute('aria-pressed', 'true');
		await expect
			.element(page.getByRole('button', { name: 'Discard 2 of characters' }))
			.not.toBeInTheDocument();
		await page.getByRole('button', { name: 'Discard 8 of dots and declare riichi' }).click();
		expect(onmove).toHaveBeenCalledWith('riichi:p8');
	});

	it('answers a discard with a call', async () => {
		const onmove = vi.fn();
		await render(Mahjong, {
			table: state(
				view({ phase: 'call', drawn: undefined, call: { from: 3, tile: 'm5' } }),
				['pon', 'chi:m3,m4', 'skip'],
				[0]
			),
			seats: table,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await expect
			.element(page.getByTestId('hint'))
			.toMatchTextContent(/Theo discarded the 5 of characters/);
		await page.getByRole('button', { name: 'Chi 3-4-5 of characters' }).click();
		expect(onmove).toHaveBeenCalledWith('chi:m3,m4');
		await page.getByRole('button', { name: 'Skip' }).click();
		expect(onmove).toHaveBeenCalledWith('skip');
	});

	it('shows a finished hand and moves on', async () => {
		const onmove = vi.fn();
		const last: Outcome = {
			kind: 'ron',
			round: 'East 1',
			winner: 1,
			from: 0,
			hand: ['m1', 'm2', 'm3', 'p4', 'p5', 'p6', 's7', 's8', 's9', 'wE', 'wE', 'dW', 'dW', 'dW'],
			melds: [],
			tile: 'dW',
			score: { yaku: [{ name: 'Haku', han: 1 }], han: 1, fu: 40, base: 320 },
			changes: [-1300, 1300, 0, 0]
		};
		await render(Mahjong, {
			table: state(
				view({ phase: 'shown', last, ready: [false, true, true, false] }),
				['next'],
				[0, 3]
			),
			seats: table,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await expect.element(page.getByText('Ana won on your discard')).toBeVisible();
		await expect.element(page.getByText('1 han 40 fu · 1,300 points')).toBeVisible();
		await expect.element(page.getByText('−1,300')).toBeVisible();
		await page.getByRole('button', { name: 'Next hand' }).click();
		expect(onmove).toHaveBeenCalledWith('next');
	});
});
