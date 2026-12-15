// The boards still waiting for their Round 3 designs: enough to see that
// each draws its game and sends the moves it offers.
import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Dominoes from './Dominoes.svelte';
import GinRummy from './GinRummy.svelte';
import Poker from './Poker.svelte';
import Spades from './Spades.svelte';
import { frame, seats, state } from './testFrame.ts';

const four = seats('Mira Okafor', 'Ana Lima', 'Raj Kumar', 'Theo Brandt');
const two = seats('Mira Okafor', 'Theo Brandt');

describe('Spades.svelte', () => {
	const view = (phase: string, trick: { seat: number; card: string }[] = []) => ({
		hand: ['2C', '9C', 'KH', 'AS'],
		counts: [4, 4, 4, 4],
		phase,
		dealer: 3,
		bids: phase === 'bid' ? [-1, -1, 3, -1] : [2, 3, 3, 4],
		tricks: [0, 0, 0, 0],
		trick,
		turn: 0,
		broken: false,
		scores: [120, 80],
		bags: [2, 1],
		history: [],
		target: 500
	});

	it('bids', async () => {
		const onmove = vi.fn();
		const legal = Array.from({ length: 14 }, (_, i) => `bid:${i}`);
		await render(Spades, {
			table: state(view('bid'), legal),
			seats: four,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('button', { name: 'Bid nil' }).click();
		expect(onmove).toHaveBeenLastCalledWith('bid:0');
		await page.getByRole('button', { name: 'Bid 4' }).click();
		expect(onmove).toHaveBeenLastCalledWith('bid:4');
	});

	it('plays a card that follows suit', async () => {
		const onmove = vi.fn();
		const v = view('play', [{ seat: 3, card: 'TC' }]);
		await render(Spades, {
			table: state(v, ['2C', '9C']),
			seats: four,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page
			.getByRole('group', { name: 'Your hand' })
			.getByRole('button', { name: '9 of clubs' })
			.click({ position: { x: 8, y: 20 } });
		expect(onmove).toHaveBeenCalledWith('9C');
	});
});

describe('GinRummy.svelte', () => {
	const view = (phase: string) => ({
		hand: [
			'3C',
			'4C',
			'5C',
			'9H',
			'9D',
			'9S',
			'KD',
			'2H',
			'2S',
			'AH',
			...(phase === 'discard' ? ['3H'] : [])
		],
		best: {
			melds: [
				['3C', '4C', '5C'],
				['9H', '9D', '9S']
			],
			deadwood: ['KD', '2H', '2S', 'AH']
		},
		counts: [phase === 'discard' ? 11 : 10, 10],
		top: '7S',
		discards: 3,
		stock: 28,
		turn: 0,
		dealer: 1,
		phase,
		scores: [12, 30],
		won: [1, 2],
		target: 100
	});

	it('draws from the stock', async () => {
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
		expect(onmove).toHaveBeenCalledWith('draw:stock');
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
		await page.getByRole('button', { name: 'Knock' }).click();
		await page
			.getByRole('group', { name: 'Your hand' })
			.getByRole('button', { name: 'king of diamonds' })
			.click({ position: { x: 8, y: 20 } });
		expect(onmove).toHaveBeenCalledWith('knock:KD');
	});
});

describe('Poker.svelte', () => {
	it('calls, raises and folds', async () => {
		const onmove = vi.fn();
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
		await render(Poker, {
			table: state(view, ['fold', 'call', 'raise:80', 'raise:200', 'raise:960']),
			seats: seats('Mira Okafor', 'Theo Brandt', 'Ana Lima'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('button', { name: 'Call 40' }).click();
		expect(onmove).toHaveBeenLastCalledWith('call');
		await page.getByRole('button', { name: 'Raise to 200' }).click();
		expect(onmove).toHaveBeenLastCalledWith('raise:200');
		await page.getByRole('button', { name: 'All in (960)' }).click();
		expect(onmove).toHaveBeenLastCalledWith('raise:960');
		await page.getByRole('button', { name: 'Fold' }).click();
		expect(onmove).toHaveBeenLastCalledWith('fold');
	});
});

describe('Dominoes.svelte', () => {
	const view = {
		variant: 'draw',
		hand: ['1-4', '3-3', '5-6'],
		counts: [3, 5],
		line: ['4-2', '2-2', '2-3'],
		boneyard: 9,
		turn: 0,
		leader: 1,
		scores: [0, 12],
		target: 100,
		round: 2
	};

	it('plays a tile that fits one end at once, and asks which end otherwise', async () => {
		const onmove = vi.fn();
		await render(Dominoes, {
			table: state(view, ['1-4:L', '3-3:R', '5-6:L', '5-6:R']),
			seats: two,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		const tiles = page.getByRole('group', { name: 'Your tiles' });
		await tiles.getByRole('button', { name: '1–4' }).click();
		expect(onmove).toHaveBeenLastCalledWith('1-4:L');
		await tiles.getByRole('button', { name: '5–6' }).click();
		await page.getByRole('button', { name: 'Play here' }).last().click();
		expect(onmove).toHaveBeenLastCalledWith('5-6:R');
	});

	it('draws when nothing fits', async () => {
		const onmove = vi.fn();
		await render(Dominoes, {
			table: state(view, ['draw']),
			seats: two,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('button', { name: 'Draw a tile' }).click();
		expect(onmove).toHaveBeenCalledWith('draw');
	});
});
