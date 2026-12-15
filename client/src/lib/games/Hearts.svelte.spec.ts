import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Hearts from './Hearts.svelte';
import { frame, seats, state } from './testFrame.ts';

const players = seats('Mira Okafor', 'Raj Kumar', 'Ana Lima', 'Theo Brandt');
const hand = ['2C', '5C', '9C', '3D', 'QD', '4S', 'JS', 'AS', '3H', '8H', 'TH', 'KH', 'AH'];

/** Every way to pick three cards from a hand, as the server lists them. */
function passes(cards: string[]): string[] {
	const out: string[] = [];
	for (let i = 0; i < cards.length; i++)
		for (let j = i + 1; j < cards.length; j++)
			for (let k = j + 1; k < cards.length; k++) out.push([cards[i], cards[j], cards[k]].join(','));
	return out;
}

function view(over: Record<string, unknown> = {}) {
	return {
		hand,
		counts: [13, 13, 13, 13],
		phase: 'play' as 'play' | 'pass',
		passTo: 1,
		passed: [true, true, true, true],
		trick: [] as { seat: number; card: string }[],
		turn: 0,
		broken: false,
		taken: [0, 0, 0, 0],
		scores: [0, 0, 0, 0],
		history: [] as number[][],
		target: 100,
		...over
	};
}

const hand$ = () => page.getByRole('group', { name: 'Your hand' });
const card = (name: string) => hand$().getByRole('button', { name, exact: true });

describe('Hearts.svelte', () => {
	it('passes the three picked cards, in hand order, to the player on the left', async () => {
		const onmove = vi.fn();
		await render(Hearts, {
			table: state(view({ phase: 'pass', passed: [false, false, false, false] }), passes(hand)),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		const pass = page.getByRole('button', { name: /^(Pick|Pass)/ });
		await expect.element(pass).toHaveTextContent('Pick 3 more');
		await expect.element(pass).toBeDisabled();

		await card('ace of hearts').click();
		await card('queen of diamonds').click();
		await card('2 of clubs').click();
		await expect.element(card('ace of hearts')).toHaveAttribute('aria-pressed', 'true');

		// A fourth pick is ignored until one is put back.
		await card('king of hearts').click({ force: true });
		await expect.element(card('king of hearts')).toHaveAttribute('aria-pressed', 'false');

		await card('2 of clubs').click();
		await card('jack of spades').click();
		await expect.element(pass).toHaveTextContent('Pass to Raj');
		await pass.click();
		expect(onmove).toHaveBeenCalledWith('QD,JS,AH');
	});

	it('plays only the cards that follow suit', async () => {
		const onmove = vi.fn();
		await render(Hearts, {
			table: state(view({ trick: [{ seat: 3, card: '7S' }] }), ['4S', 'JS', 'AS']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(card('king of hearts')).toHaveAttribute('aria-disabled', 'true');
		await card('king of hearts').click({ force: true });
		expect(onmove).not.toHaveBeenCalled();

		await expect.element(card('jack of spades')).toHaveAttribute('aria-disabled', 'false');
		await card('jack of spades').click();
		expect(onmove).toHaveBeenCalledWith('JS');
		await expect.element(page.getByText('Theo led spades · your turn')).toBeVisible();
	});

	it('leaves the finished trick in the middle, naming who took it', async () => {
		await render(Hearts, {
			table: state(
				view({
					lastTrick: [
						{ seat: 1, card: '9D' },
						{ seat: 2, card: 'JD' },
						{ seat: 3, card: '4H' },
						{ seat: 0, card: '3D' }
					]
				}),
				[],
				[2]
			),
			seats: players,
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});

		await expect.element(page.getByText('Ana took the trick')).toBeVisible();
		await expect.element(page.getByText('Ana took it · 1 point')).toBeVisible();
		await expect
			.element(page.getByRole('group', { name: 'Trick' }).getByRole('img', { name: 'Ana: jack of diamonds' }))
			.toBeVisible();
	});
});
