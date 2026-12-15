import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Backgammon from './Backgammon.svelte';
import { frame, seats, state } from './testFrame.ts';

const players = seats('Mira Okafor', 'Theo Brandt');

/** The position of the design: your checkers positive, from your side. */
function view(phase: 'roll' | 'decide' | 'move' = 'move') {
	const points = Array(24).fill(0);
	Object.assign(points, { 23: 2, 12: 4, 7: 3, 5: 5, 4: 1 });
	Object.assign(points, { 0: -2, 11: -5, 16: -3, 18: -4, 19: -1 });
	return {
		points,
		bar: [0, 0],
		off: [0, 0],
		pips: [159, 167],
		turn: 0,
		phase,
		roll: phase === 'move' ? [5, 3] : [0, 0],
		dice: phase === 'move' ? [5, 3] : [],
		moves: [],
		cube: true,
		cubeValue: 1,
		cubeOwner: -1,
		crawford: false,
		match: 5,
		score: [2, 1],
		games: []
	};
}

const point = (n: number) => page.getByRole('button', { name: new RegExp(`^Point ${n},`) });

describe('Backgammon.svelte', () => {
	it('moves a checker to the point you pick', async () => {
		const onmove = vi.fn();
		await render(Backgammon, {
			table: state(view(), ['13/8', '13/10', '8/3', '8/5', '6/3', '6/1', '24/21']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await point(8).click();
		expect(onmove).not.toHaveBeenCalled();
		await expect.element(point(3)).toHaveAccessibleName('Point 3, empty, move here');
		await point(3).click();
		expect(onmove).toHaveBeenCalledWith('8/3');
	});

	it('moves at once when a checker has only one place to go', async () => {
		const onmove = vi.fn();
		await render(Backgammon, {
			table: state(view(), ['13/8', '13/10', '24/21']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await point(24).click();
		expect(onmove).toHaveBeenCalledWith('24/21');
	});

	it('rolls or offers a double before the roll', async () => {
		const onmove = vi.fn();
		await render(Backgammon, {
			table: state(view('roll'), ['roll', 'double']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: 'Offer double' }).click();
		expect(onmove).toHaveBeenLastCalledWith('double');
		await page.getByRole('complementary').getByRole('button', { name: 'Roll' }).click();
		expect(onmove).toHaveBeenLastCalledWith('roll');
	});

	it('takes or drops a double', async () => {
		const onmove = vi.fn();
		const v = { ...view('decide'), turn: 1 };
		await render(Backgammon, {
			table: state(v, ['take', 'drop']),
			seats: players,
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: 'Take' }).click();
		expect(onmove).toHaveBeenCalledWith('take');
	});
});
