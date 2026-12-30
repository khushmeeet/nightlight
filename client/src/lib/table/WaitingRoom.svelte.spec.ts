import { afterEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { api, ApiError, type SeatInfo } from '../api.ts';
import type { TableLive } from '../live.svelte.ts';
import WaitingRoom from './WaitingRoom.svelte';

// What the host and the others can do in the waiting room about someone
// who isn't coming.

const seats: SeatInfo[] = [
	{ seat: 0, kind: 'member', name: 'Ana', handle: 'ana', host: true, ready: true, connected: true },
	{ seat: 1, kind: 'member', name: 'Raj', handle: 'raj', ready: false, connected: false },
	{ seat: 2, kind: 'guest', name: 'Theo', ready: true, connected: true },
	{ seat: 3, kind: 'open', ready: false, connected: false }
];

function room(me: number, fillWithBots = true) {
	const live = {
		slug: 'rosy-wren-51',
		game: 'hearts',
		seat: me,
		host: me === 0,
		lobby: {
			v: 4,
			setup: { players: 4, fillWithBots, pace: 'live' },
			seats,
			openSeats: 1,
			canStart: false
		}
	} as unknown as TableLive;
	return render(WaitingRoom, { live });
}

afterEach(() => vi.restoreAllMocks());

describe('WaitingRoom', () => {
	it('lets the host remove someone who is holding the game up', async () => {
		const remove = vi.spyOn(api, 'removePlayer').mockResolvedValue();
		await room(0);
		await expect.element(page.getByText('Waiting for Raj to get ready.')).toBeVisible();
		await page.getByRole('button', { name: 'Remove Raj' }).click();
		const dialog = page.getByRole('dialog', { name: 'Remove Raj?' });
		await expect.element(dialog.getByText(/If nobody takes the seat, a bot will\./)).toBeVisible();
		expect(remove).not.toHaveBeenCalled();
		await dialog.getByRole('button', { name: 'Remove', exact: true }).click();
		expect(remove).toHaveBeenCalledExactlyOnceWith('rosy-wren-51', 1, 'Raj');
		await expect.element(dialog).not.toBeInTheDocument();
	});

	it('removes nobody when the host thinks again', async () => {
		const remove = vi.spyOn(api, 'removePlayer').mockResolvedValue();
		await room(0, false);
		await page.getByRole('button', { name: 'Remove Theo' }).click();
		const dialog = page.getByRole('dialog', { name: 'Remove Theo?' });
		await expect
			.element(dialog.getByText(/You can’t start until someone takes the seat\./))
			.toBeVisible();
		await dialog.getByRole('button', { name: 'Keep them' }).click();
		await expect.element(dialog).not.toBeInTheDocument();
		expect(remove).not.toHaveBeenCalled();
	});

	it('says so when the player had already left', async () => {
		vi.spyOn(api, 'removePlayer').mockRejectedValue(
			new ApiError(409, 'seat_changed', 'That player has already left the seat.')
		);
		await room(0);
		await page.getByRole('button', { name: 'Remove Raj' }).click();
		await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
		await expect.element(page.getByText('That player has already left the seat.')).toBeVisible();
	});

	it('offers it to nobody but the host, and never for the host', async () => {
		await room(0);
		await expect.element(page.getByRole('button', { name: /^Remove/ })).toHaveLength(2);
		await expect.element(page.getByRole('button', { name: 'Remove Ana' })).not.toBeInTheDocument();
	});

	it('shows the others no way to remove anyone', async () => {
		await room(2);
		await expect.element(page.getByRole('button', { name: 'Leave table' })).toBeVisible();
		await expect.element(page.getByRole('button', { name: /^Remove/ })).not.toBeInTheDocument();
	});
});
