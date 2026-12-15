import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Eights from './Eights.svelte';
import { frame, seats, state } from './testFrame.ts';

const players = seats('Mira Okafor', 'Raj Kumar', 'Ana Lima');

function view(hand: string[], top = '7D') {
	return {
		hand,
		counts: [hand.length, 2, 4],
		top,
		suit: top[1],
		stock: 20,
		turn: 0,
		direction: 1
	};
}

const card = (name: string) =>
	page.getByRole('group', { name: 'Your hand' }).getByRole('button', { name, exact: true });

describe('Eights.svelte', () => {
	it('plays a card that matches, and not one that doesn’t', async () => {
		const onmove = vi.fn();
		await render(Eights, {
			table: state(view(['3D', '7S', 'KC']), ['3D', '7S', 'draw']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(page.getByRole('status')).toHaveTextContent('Play on diamonds or a seven');
		await expect
			.element(page.getByTestId('hint'))
			.toHaveTextContent('Play a diamond, a seven, or an eight. Your playable cards are raised.');
		await card('king of clubs').click({ force: true });
		expect(onmove).not.toHaveBeenCalled();
		await card('7 of spades').click();
		expect(onmove).toHaveBeenCalledWith('7S');
	});

	it('on an eight, offers only its suit or another eight', async () => {
		await render(Eights, {
			table: state(view(['8C', '9C', 'AC'], '8D'), ['8C:C', '8C:D', '8C:H', '8C:S']),
			seats: players,
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});

		await expect.element(page.getByRole('status')).toHaveTextContent('Play on diamonds');
		await expect
			.element(page.getByTestId('hint'))
			.toHaveTextContent('Play a diamond, an eight. Your playable cards are raised.');
		await expect.element(card('8 of clubs')).toHaveAttribute('aria-disabled', 'false');
		await expect.element(card('9 of clubs')).toHaveAttribute('aria-disabled', 'true');
	});

	it('asks for a suit when an eight is played', async () => {
		const onmove = vi.fn();
		await render(Eights, {
			table: state(view(['8C', 'KC']), ['8C:C', '8C:D', '8C:H', '8C:S', 'draw']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await card('8 of clubs').click();
		const suits = page.getByRole('group', { name: 'Name a suit' });
		await expect.element(suits).toBeVisible();
		expect(onmove).not.toHaveBeenCalled();

		await suits.getByRole('button', { name: 'Cancel' }).click();
		await expect.element(suits).not.toBeInTheDocument();

		await card('8 of clubs').click();
		await page.getByRole('group', { name: 'Name a suit' }).getByRole('button', { name: 'hearts' }).click();
		expect(onmove).toHaveBeenCalledWith('8C:H');
	});

	it('draws from the stock when nothing can be played', async () => {
		const onmove = vi.fn();
		await render(Eights, {
			table: state(view(['KC', '2S']), ['draw']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(card('king of clubs')).toHaveAttribute('aria-disabled', 'true');
		// The stock on the table and the button in the side panel both draw.
		const draws = page.getByRole('button', { name: 'Draw a card' });
		await expect.element(draws.nth(0)).toBeVisible();
		await draws.nth(1).click();
		expect(onmove).toHaveBeenCalledWith('draw');
	});

	it('shows the others round the table with their cards left', async () => {
		await render(Eights, {
			table: state(view(['KC']), [], [1]),
			seats: players,
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});

		await expect.element(page.getByRole('img', { name: 'Raj has 2 cards' })).toBeVisible();
		await expect.element(page.getByRole('img', { name: 'Ana has 4 cards' })).toBeVisible();
		await expect.element(card('king of clubs')).toHaveAttribute('aria-disabled', 'true');
	});
});
