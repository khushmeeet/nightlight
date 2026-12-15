import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Ludo from './Ludo.svelte';
import { frame, seats, state } from './testFrame.ts';

const players = seats('Mira Okafor', 'Ana Lima', 'Raj Kumar', 'Theo Brandt');

function view(phase: 'roll' | 'move', roll = 0) {
	return {
		quarters: [0, 1, 2, 3],
		tokens: [
			[3, 16, -1, -1],
			[-1, -1, 5, 20],
			[-1, -1, 30, 8],
			[-1, -1, -1, 45]
		],
		turn: 0,
		phase,
		roll
	};
}

describe('Ludo.svelte', () => {
	it('rolls the die', async () => {
		const onmove = vi.fn();
		await render(Ludo, {
			table: state(view('roll'), ['roll']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: 'Roll' }).click();
		expect(onmove).toHaveBeenCalledWith('roll');
	});

	it('moves a glowing token', async () => {
		const onmove = vi.fn();
		await render(Ludo, {
			table: state(view('move', 5), ['move:0', 'move:1']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await expect.element(page.getByRole('img', { name: 'The die shows 5' })).toBeVisible();
		await page.getByRole('button', { name: 'Move your token 2, 16 squares round' }).click();
		expect(onmove).toHaveBeenCalledWith('move:1');
		// Tokens that can't move aren't buttons.
		await expect
			.element(page.getByRole('button', { name: /Move your token 3/ }))
			.not.toBeInTheDocument();
	});

	it('lists the players in turn order with their tokens out', async () => {
		await render(Ludo, {
			table: state(view('roll'), [], [1]),
			seats: players,
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});

		const panel = page.getByRole('complementary');
		await expect.element(panel.getByText('Ana')).toBeVisible();
		await expect.element(panel.getByText('2 out').first()).toBeVisible();
	});
});
