import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import '../../app.css';
import type { GameState } from '../live.svelte.ts';
import Go from './Go.svelte';
import { frame } from './testFrame.ts';

interface View {
	size: number;
	board: string;
	blackSeat: number;
	turn: string;
	prisoners: number[];
	komi: number;
	moves: number;
	last?: string;
	lastBy?: string;
	phase: string;
	dead: string[];
	accepted: boolean[];
	count?: { territory: number[]; prisoners: number[]; halves: number[] };
}

/** A 9 by 9 board from rows drawn top first. */
const rows = (...r: string[]) => r.join('');
const empty9 = '.'.repeat(81);

function view(over: Partial<View> = {}): View {
	return {
		size: 9,
		board: empty9,
		blackSeat: 0,
		turn: 'black',
		prisoners: [0, 0],
		komi: 6.5,
		moves: 0,
		phase: 'play',
		dead: [],
		accepted: [false, false],
		...over
	};
}

function state(v: View, legal: string[], toMove = [0]): GameState<View> {
	return { v: 1, phase: 'playing', seat: 0, seats: [], view: v, toMove, legal };
}

describe('Go.svelte', () => {
	it('places a stone on a legal point and passes', async () => {
		const onmove = vi.fn();
		await render(Go, {
			table: state(view(), ['pass', 'E5', 'C3']),
			seats: [],
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		// Only legal points can be pressed.
		await expect.element(page.getByRole('button', { name: /^D4,/ })).not.toBeInTheDocument();
		await page.getByRole('button', { name: 'E5, empty, play here' }).click();
		expect(onmove).toHaveBeenCalledWith('E5');
		await page.getByRole('button', { name: 'Pass' }).click();
		expect(onmove).toHaveBeenCalledWith('pass');
	});

	it('shows captures with komi and the last move', async () => {
		const board = rows(
			'.........',
			'.........',
			'....x....',
			'.....o...',
			'.........',
			'.........',
			'.........',
			'.........',
			'.........'
		);
		await render(Go, {
			table: state(view({ board, prisoners: [2, 1], last: 'F6', lastBy: 'white', moves: 2 }), []),
			seats: [],
			me: 0,
			canMove: false,
			onmove: vi.fn(),
			frame
		});
		await expect.element(page.getByText('1 + 6.5 komi')).toBeVisible();
		await expect.element(page.getByLabelText('Go board, 9 by 9')).toBeVisible();
	});

	it('marks groups dead and accepts the count', async () => {
		const board = rows(
			'...xo....',
			'...xo....',
			'.o.xo....',
			'...xo....',
			'...xo....',
			'...xo....',
			'...xo....',
			'...xo....',
			'...xo....'
		);
		const stones = [...board].flatMap((ch, p) =>
			ch === '.' ? [] : ['mark:' + 'ABCDEFGHJ'[p % 9] + String(9 - Math.floor(p / 9))]
		);
		const onmove = vi.fn();
		await render(Go, {
			table: state(
				view({
					board,
					phase: 'count',
					dead: ['B7'],
					count: { territory: [27, 36], prisoners: [1, 0], halves: [56, 85] }
				}),
				['accept', 'resume', ...stones],
				[0, 1]
			),
			seats: [],
			me: 0,
			canMove: true,
			onmove,
			frame
		});
		await expect.element(page.getByText('42.5')).toBeVisible();
		await page.getByRole('button', { name: 'B7, white stone, marked dead' }).click();
		expect(onmove).toHaveBeenCalledWith('mark:B7');
		await page.getByRole('button', { name: 'Accept count' }).click();
		expect(onmove).toHaveBeenCalledWith('accept');
		await page.getByRole('button', { name: 'Resume play' }).click();
		expect(onmove).toHaveBeenCalledWith('resume');
	});
});
