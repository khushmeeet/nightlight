import type { Page } from '@playwright/test';
import { expect, guest, keepPass, member, test, type Player } from './server.ts';

// Games played through the web app against the real server and database:
// moves the board doesn't offer can't be made, and a dropped connection,
// a reload, a deploy or a crash doesn't lose a game that can be kept.

const column = (p: Page, n: number) => p.getByRole('button', { name: `Drop in column ${n}` });
const reconnecting = (p: Page) => p.getByRole('status').filter({ hasText: 'Reconnecting…' });

/**
 * Mover drops a disc in column n. First the board must offer it to the
 * mover and not to the other player, whose turn it isn't.
 */
async function drop(mover: Player, other: Player, n: number) {
	await expect(column(mover.page, n)).toBeEnabled();
	for (let c = 1; c <= 7; c++) await expect(column(other.page, c)).toBeDisabled();
	await column(mover.page, n).click();
	await expect(column(mover.page, n)).toBeDisabled();
}

/** Checks the game is over, won by winner. */
async function wonBy(winner: Player, loser: Player) {
	await expect(winner.page.locator('#gt-result')).toBeVisible();
	await expect(winner.page.getByText('Well played.').first()).toBeVisible();
	await expect(loser.page.getByText('Rematch to play the same people again.').first()).toBeVisible();
	for (const p of [winner, loser]) {
		for (let c = 1; c <= 7; c++) await expect(column(p.page, c)).toBeDisabled();
	}
}

/** Theo makes a table as a guest, Mia joins it from the link, and they start. */
async function startGuestGame(theo: Player, mia: Player): Promise<string> {
	const res = await theo.context.request.post('/api/tables', { data: { game: 'four-in-a-row', name: 'Theo' } });
	expect(res.status()).toBe(201);
	const { slug, token } = (await res.json()) as { slug: string; token: string };
	await keepPass(theo, slug, token);
	await theo.page.goto(`/t/${slug}`);
	await expect(theo.page.getByRole('button', { name: 'Start game' })).toBeDisabled();

	await mia.page.goto(`/t/${slug}`);
	await mia.page.getByLabel('Your name').fill('Mia');
	await mia.page.getByRole('button', { name: 'Take a seat' }).click();
	await mia.page.getByRole('button', { name: 'I’m ready' }).click();
	await theo.page.getByRole('button', { name: 'Start game' }).click();
	return slug;
}

test('guests play to the end, and the board only offers moves the server allows', async ({ browser, server }) => {
	const theo = await guest(browser, server);
	const mia = await guest(browser, server);
	await startGuestGame(theo, mia);

	// They fill the first column, which is then offered to nobody.
	for (let i = 0; i < 6; i++) await drop(i % 2 ? mia : theo, i % 2 ? theo : mia, 1);
	await expect(column(theo.page, 2)).toBeEnabled();
	await expect(column(theo.page, 1)).toBeDisabled();

	for (let i = 0; i < 3; i++) {
		await drop(theo, mia, 4);
		await drop(mia, theo, 5);
	}
	await drop(theo, mia, 4);
	await wonBy(theo, mia);
});

test('a dropped connection and a reload lose nothing', async ({ browser, server }) => {
	const theo = await guest(browser, server);
	const mia = await guest(browser, server);
	// Mia's table connections pass through here, so one can be cut.
	const sockets: { close: () => Promise<void> }[] = [];
	await mia.context.routeWebSocket(/\/live$/, (ws) => {
		ws.connectToServer();
		sockets.push(ws);
	});
	await startGuestGame(theo, mia);
	await drop(theo, mia, 4);
	await drop(mia, theo, 5);

	// Mia's connection drops: she is shown reconnecting, and is soon back.
	await sockets[sockets.length - 1].close();
	await expect(reconnecting(mia.page)).toBeVisible();
	await expect(reconnecting(mia.page)).toBeHidden();
	await drop(theo, mia, 4);
	await drop(mia, theo, 5);

	// Theo reloads: the game is as it was.
	await theo.page.reload();
	await drop(theo, mia, 4);
	await drop(mia, theo, 5);
	await drop(theo, mia, 4);
	await wonBy(theo, mia);
});

test('members play on through a deploy and a crash', async ({ browser, server }) => {
	const ada = await member(browser, server, 'ada');
	const bea = await member(browser, server, 'bea');
	const res = await ada.context.request.post('/api/tables', { data: { game: 'four-in-a-row' } });
	expect(res.status()).toBe(201);
	const { slug } = (await res.json()) as { slug: string };
	await ada.page.goto(`/t/${slug}`);
	await bea.page.goto(`/t/${slug}`);
	await bea.page.getByRole('button', { name: 'Take a seat' }).click();
	await bea.page.getByRole('button', { name: 'I’m ready' }).click();
	await ada.page.getByRole('button', { name: 'Start game' }).click();
	await drop(ada, bea, 4);
	await drop(bea, ada, 5);

	for (const signal of ['SIGTERM', 'SIGKILL'] as const) {
		await server.stop(signal);
		for (const p of [ada, bea]) await expect(reconnecting(p.page)).toBeVisible();
		await server.start();
		for (const p of [ada, bea]) await expect(reconnecting(p.page)).toBeHidden({ timeout: 40_000 });
		// The board is as it was: the game goes on from where it stood,
		// and ends when Ada's fourth disc lands in column 4.
		await drop(ada, bea, 4);
		await drop(bea, ada, 5);
	}
	await drop(ada, bea, 4);
	await wonBy(ada, bea);
});

test('guests are told when a restart loses their table', async ({ browser, server }) => {
	const theo = await guest(browser, server);
	const mia = await guest(browser, server);
	await startGuestGame(theo, mia);
	await drop(theo, mia, 4);

	await server.stop();
	for (const p of [theo, mia]) {
		await expect(p.page.getByText('This table has closed')).toBeVisible();
		await expect(p.page.getByText('Nightlight restarted, and guest tables could not be kept.')).toBeVisible();
	}
	await server.start();
	// Nothing comes back for them to reconnect to.
	await theo.page.reload();
	await expect(theo.page.getByText('Table not found')).toBeVisible();
});

test('the host starts a rematch without someone who left', async ({ browser, server }) => {
	const theo = await guest(browser, server);
	const mia = await guest(browser, server);
	const res = await theo.context.request.post('/api/tables', {
		data: { game: 'four-in-a-row', name: 'Theo', setup: { fillWithBots: true } }
	});
	const { slug, token } = (await res.json()) as { slug: string; token: string };
	await keepPass(theo, slug, token);
	await theo.page.goto(`/t/${slug}`);
	await mia.page.goto(`/t/${slug}`);
	await mia.page.getByLabel('Your name').fill('Mia');
	await mia.page.getByRole('button', { name: 'Take a seat' }).click();
	await mia.page.getByRole('button', { name: 'I’m ready' }).click();
	await theo.page.getByRole('button', { name: 'Start game' }).click();
	await expect(column(theo.page, 1)).toBeEnabled();
	await theo.page.getByRole('button', { name: 'Resign' }).click();
	await theo.page.getByRole('dialog').getByRole('button', { name: 'Resign' }).click();

	// Mia goes, and the rematch has a seat for Mia all the same.
	await expect(mia.page.locator('#gt-result')).toBeVisible();
	await mia.page.goto('about:blank');
	await theo.page.getByRole('button', { name: 'Rematch' }).click();
	const start = theo.page.getByRole('button', { name: 'Start game' });
	await expect(theo.page.getByText('Waiting for Mia to get ready.')).toBeVisible();
	await expect(start).toBeDisabled();
	await theo.page.getByRole('button', { name: 'Remove Mia' }).click();
	await theo.page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
	await start.click();
	await expect(column(theo.page, 1)).toBeVisible();
});
