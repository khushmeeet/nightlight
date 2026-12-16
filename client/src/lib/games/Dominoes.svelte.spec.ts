import '../../app.css';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import Dominoes from './Dominoes.svelte';
import { frame, seats, state } from './testFrame.ts';

const two = seats('Mira Okafor', 'Theo Brandt');
const view = {
	variant: 'draw',
	hand: ['1-4', '3-3', '5-6'],
	counts: [3, 5],
	line: ['4-2', '2-2', '2-6'],
	boneyard: 9,
	turn: 0,
	leader: 1,
	scores: [0, 12],
	target: 100,
	round: 2
};

describe('Dominoes.svelte', () => {
	it('marks the open ends, and plays a tile that fits one end at once', async () => {
		const onmove = vi.fn();
		await render(Dominoes, {
			table: state(view, ['1-4:L', '5-6:R']),
			seats: two,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await expect.element(page.getByRole('img', { name: 'Open end at the start of the line: 4' })).toBeVisible();
		await expect.element(page.getByRole('img', { name: 'Open end at the end of the line: 6' })).toBeVisible();
		await expect.element(page.getByText('Open ends: 4 and 6 · play a 4 or a 6')).toBeVisible();
		const tiles = page.getByRole('group', { name: 'Your tiles' });
		await expect.element(tiles.getByRole('button', { name: '3–3' })).toHaveAttribute('aria-disabled', 'true');
		await tiles.getByRole('button', { name: '1–4' }).click();
		expect(onmove).toHaveBeenLastCalledWith('1-4:L');
	});

	it('asks which end when a tile fits both', async () => {
		const onmove = vi.fn();
		await render(Dominoes, {
			table: state({ ...view, line: ['6-2', '2-6'] }, ['5-6:L', '5-6:R']),
			seats: two,
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await page.getByRole('group', { name: 'Your tiles' }).getByRole('button', { name: '5–6' }).click();
		await page.getByRole('button', { name: 'Play the 5–6 at the end of the line, on the 6' }).click();
		expect(onmove).toHaveBeenLastCalledWith('5-6:R');
	});

	it('bends a long line back across the table', async () => {
		const line = ['6-3', '3-3', '3-1', '1-5', '5-5', '5-2', '2-4', '4-0', '0-6', '6-6', '6-2', '2-1', '1-1', '1-0'];
		await render(Dominoes, {
			table: state({ ...view, line }, ['draw']),
			seats: two,
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});
		const drawn = page.getByRole('group', { name: 'The line' }).getByRole('img');
		await expect.element(drawn.first()).toBeVisible();
		const group = page.getByRole('group', { name: 'The line' }).element() as HTMLElement;
		expect(group.scrollWidth).toBeLessThanOrEqual(group.clientWidth);
		expect(group.offsetHeight).toBeGreaterThan(100);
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
		await page.getByRole('button', { name: 'Draw from the boneyard' }).click();
		expect(onmove).toHaveBeenCalledWith('draw');
	});
});
