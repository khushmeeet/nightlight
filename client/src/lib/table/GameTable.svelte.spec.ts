import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import type { SeatInfo } from '../api.ts';
import { deadlineText } from '../format.ts';
import type { TableLive } from '../live.svelte.ts';
import GameTable from './GameTable.svelte';

// What the table says about whose turn it is, and how long they have.

const by = '2026-01-02T14:05:00Z';

function seat(n: number, name: string, more: Partial<SeatInfo> = {}): SeatInfo {
	return { seat: n, kind: 'member', name, ready: true, connected: true, ...more };
}

function show(toMove: number[], seats: SeatInfo[], moveBy?: string, turnsHidden?: boolean) {
	const live = {
		slug: 'rosy-wren-51',
		game: 'four-in-a-row',
		seat: 0,
		host: true,
		phase: 'playing',
		status: 'open',
		notice: '',
		away: {},
		draw: null,
		rematch: null,
		clock: null,
		state: {
			v: 3,
			phase: 'playing',
			seat: 0,
			seats,
			view: { cells: Array.from({ length: 6 }, () => Array<number>(7).fill(0)), turn: toMove[0], win: null },
			toMove,
			moveBy,
			turnsHidden,
			legal: []
		}
	} as unknown as TableLive;
	return render(GameTable, { live, setup: { players: seats.length, fillWithBots: false, pace: 'slow', options: {} } });
}

describe('GameTable while turns are hidden', () => {
	it('says only that claims are awaited', async () => {
		await show([], [seat(0, 'Ana'), seat(1, 'Raj')], undefined, true);
		await expect.element(page.getByText('Waiting for claims').first()).toBeVisible();
	});

	it('still tells a player it is their turn', async () => {
		await show([0], [seat(0, 'Ana'), seat(1, 'Raj')], undefined, true);
		await expect.element(page.getByText('Your move').first()).toBeVisible();
		await expect.element(page.getByText('Waiting for claims')).not.toBeInTheDocument();
	});
});

describe('GameTable in a slow game', () => {
	it('tells the player to move how long they have', async () => {
		await show([0], [seat(0, 'Ana'), seat(1, 'Raj')], by);
		await expect.element(page.getByText(`You have until ${deadlineText(by)}.`).first()).toBeVisible();
	});

	it('tells the others how long that player has', async () => {
		await show([1], [seat(0, 'Ana'), seat(1, 'Raj')], by);
		await expect.element(page.getByText(`They have until ${deadlineText(by)}.`).first()).toBeVisible();
	});

	it('says nothing when nobody is waiting', async () => {
		await show([0], [seat(0, 'Ana'), seat(1, 'Pip', { kind: 'bot' })]);
		await expect.element(page.getByText('Your move').first()).toBeVisible();
		await expect.element(page.getByText(/have until/)).not.toBeInTheDocument();
	});

	it('tells a player who took too long that the game went on', async () => {
		await show([1], [seat(0, 'Ana', { out: true }), seat(1, 'Raj'), seat(2, 'Theo')], by);
		await expect.element(page.getByText(/You were away too long/).first()).toBeVisible();
		await expect.element(page.getByText(/You resigned/)).not.toBeInTheDocument();
		await expect.element(page.getByText(/have until/)).not.toBeInTheDocument();
	});
});
