import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Solitaire from './Solitaire.svelte';
import { frame, seats, state } from './testFrame.ts';

function view() {
	return {
		draw: 3,
		stock: 12,
		waste: ['TC', '4H', '7D'],
		wasteCount: 9,
		foundations: [[], [], ['AS', '2S', '3S'], ['AH']],
		columns: [
			{ hidden: 0, shown: ['KS', 'QH', 'JC'] },
			{ hidden: 1, shown: ['9D', '8S'] },
			{ hidden: 2, shown: ['6H'] },
			{ hidden: 3, shown: ['QS'] },
			{ hidden: 4, shown: ['7C'] },
			{ hidden: 5, shown: ['KD'] },
			{ hidden: 6, shown: ['5S', '4D'] }
		],
		moves: 48,
		score: 340,
		passes: 1,
		won: false
	};
}

const layout = () => page.getByRole('group', { name: 'Klondike layout' });

describe('Solitaire.svelte', () => {
	it('moves a card that can go only one place when it is pressed', async () => {
		const onmove = vi.fn();
		await render(Solitaire, {
			table: state(view(), ['draw', 'w-t1', 'undo', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await layout().getByRole('button', { name: '7 of diamonds' }).click();
		expect(onmove).toHaveBeenCalledWith('w-t1');
	});

	it('asks where a card goes when it can go to more than one place', async () => {
		const onmove = vi.fn();
		await render(Solitaire, {
			table: state(view(), ['draw', 't6-f', 't6-t0', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await layout().getByRole('button', { name: '4 of diamonds' }).click();
		expect(onmove).not.toHaveBeenCalled();
		await expect
			.element(layout().getByRole('button', { name: '4 of diamonds' }))
			.toHaveAttribute('aria-pressed', 'true');
		await expect
			.element(
				layout().getByRole('button', {
					name: 'Put it on the hearts foundation'
				})
			)
			.toBeVisible();
		await layout().getByRole('button', { name: 'Put it on column 1' }).click();
		expect(onmove).toHaveBeenCalledWith('t6-t0');
	});

	it('moves a run from the middle of a column', async () => {
		const onmove = vi.fn();
		await render(Solitaire, {
			table: state(view(), ['draw', 't0.1-t5', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await layout().getByRole('button', { name: 'jack of clubs' }).click({ force: true });
		expect(onmove).not.toHaveBeenCalled();
		// Only the top strip of a covered card shows.
		await layout()
			.getByRole('button', { name: 'queen of hearts' })
			.click({ position: { x: 30, y: 8 } });
		expect(onmove).toHaveBeenCalledWith('t0.1-t5');
	});

	it('turns over the stock, undoes and hints', async () => {
		const onmove = vi.fn();
		await render(Solitaire, {
			table: state(view(), ['draw', 'w-t1', 'undo', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: /^Stock, 12 cards/ }).click();
		expect(onmove).toHaveBeenLastCalledWith('draw');
		await page.getByRole('button', { name: 'Undo' }).click();
		expect(onmove).toHaveBeenLastCalledWith('undo');
		await page.getByRole('button', { name: 'Hint' }).click();
		await expect
			.element(layout().getByRole('button', { name: '7 of diamonds, suggested' }))
			.toBeVisible();
	});
});
