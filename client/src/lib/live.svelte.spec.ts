import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { guestTokens } from './api.ts';
import { Rejected, TableLive, WELCOME_TIMEOUT } from './live.svelte.ts';

// TableLive against a fake socket, on fake time: what the app does when
// the connection drops, the server restarts or refuses it, or the network
// dies without a word.

type Sent = Record<string, unknown>;

class FakeSocket {
	static readonly CONNECTING = 0;
	static readonly OPEN = 1;
	static readonly CLOSING = 2;
	static readonly CLOSED = 3;
	static all: FakeSocket[] = [];

	readyState = FakeSocket.CONNECTING;
	sent: Sent[] = [];
	closedByApp = false;
	onopen: ((e: unknown) => void) | null = null;
	onmessage: ((e: { data: string }) => void) | null = null;
	onclose: ((e: { code: number; reason: string }) => void) | null = null;

	constructor(readonly url: string) {
		FakeSocket.all.push(this);
	}

	send(data: string) {
		if (this.readyState !== FakeSocket.OPEN) throw new Error('send on a socket that is not open');
		this.sent.push(JSON.parse(data) as Sent);
	}

	// The app closing the socket. Like a browser on a dead network, the
	// close event doesn't come.
	close() {
		this.closedByApp = true;
		this.readyState = FakeSocket.CLOSING;
	}

	// The server's side.
	open() {
		this.readyState = FakeSocket.OPEN;
		this.onopen?.({});
	}
	receive(m: Sent) {
		this.onmessage?.({ data: JSON.stringify(m) });
	}
	drop(code = 1006, reason = '') {
		this.readyState = FakeSocket.CLOSED;
		this.onclose?.({ code, reason });
	}
	welcome(v = 1) {
		this.receive({ type: 'welcome', v, game: 'four-in-a-row', seat: 0, host: true, phase: 'playing' });
	}
	types() {
		return this.sent.map((m) => m.type);
	}
}

const slug = 'quiet-owl-12';
let live: TableLive;

function sockets() {
	return FakeSocket.all.length;
}
function last() {
	return FakeSocket.all[FakeSocket.all.length - 1];
}
/** Opens the newest socket and welcomes it. */
function connected(v = 1) {
	last().open();
	last().welcome(v);
	expect(live.status).toBe('open');
	return last();
}
/** Waits until just before ms, checks no socket was opened, then on. */
function reconnectsAfter(ms: number) {
	const before = sockets();
	vi.advanceTimersByTime(ms - 1);
	expect(sockets(), `no reconnect before ${ms}ms`).toBe(before);
	vi.advanceTimersByTime(1);
	expect(sockets(), `a reconnect at ${ms}ms`).toBe(before + 1);
}
function setVisibility(state: DocumentVisibilityState) {
	Object.defineProperty(document, 'visibilityState', { value: state, configurable: true });
	document.dispatchEvent(new Event('visibilitychange'));
}

beforeEach(() => {
	FakeSocket.all = [];
	vi.useFakeTimers();
	vi.stubGlobal('WebSocket', FakeSocket);
	// No spread in the waits, so they can be checked exactly.
	vi.spyOn(Math, 'random').mockReturnValue(0.5);
	localStorage.clear();
	live = new TableLive(slug);
});

afterEach(() => {
	live.stop();
	Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true });
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe('TableLive', () => {
	it('says hello with the guest pass, and is open once welcomed', () => {
		guestTokens.set(slug, 'guest.pass');
		live.start();
		expect(live.status).toBe('connecting');
		expect(last().url).toMatch(new RegExp(`/api/tables/${slug}/live$`));
		last().open();
		expect(last().sent).toEqual([{ type: 'hello', ref: 'hello', token: 'guest.pass' }]);
		last().welcome(7);
		expect(live.status).toBe('open');
		expect(live.v).toBe(7);
	});

	it('members say hello without a token: their cookie is enough', () => {
		live.start();
		last().open();
		expect(last().sent).toEqual([{ type: 'hello', ref: 'hello' }]);
	});

	it('reconnects after a drop, waiting longer each time up to 30 seconds', () => {
		live.start();
		connected();
		last().drop();
		expect(live.status).toBe('reconnecting');
		expect(live.closed).toBeNull();
		for (const wait of [1, 2, 4, 8, 16, 30, 30]) {
			reconnectsAfter(wait * 1000);
			last().drop(); // the server is still down
		}
		// Once a connection is welcomed, the next drop waits a second again.
		reconnectsAfter(30_000);
		connected();
		last().drop();
		reconnectsAfter(1000);
	});

	it('spreads reconnects out, so a restart is not met by everyone at once', () => {
		live.start();
		connected();
		vi.mocked(Math.random).mockReturnValue(0);
		last().drop();
		reconnectsAfter(750);
		vi.mocked(Math.random).mockReturnValue(0.999);
		last().drop();
		const before = sockets();
		vi.advanceTimersByTime(2000 * 1.24);
		expect(sockets()).toBe(before);
		vi.advanceTimersByTime(2000 * 0.01);
		expect(sockets()).toBe(before + 1);
	});

	it('keeps reconnecting through a restart and a database outage', () => {
		live.start();
		connected();
		// A member's socket closes as the server restarts…
		last().drop(1000, 'restarting');
		expect(live.status).toBe('reconnecting');
		reconnectsAfter(1000);
		// …the new server isn't ready yet…
		last().open();
		last().drop(1012, 'restarting');
		reconnectsAfter(2000);
		// …then it can't reach its database to check who this is…
		last().open();
		last().drop(1013, 'try again');
		expect(live.closed).toBeNull();
		reconnectsAfter(4000);
		// …and then all is well, at the version it kept.
		connected(5);
		expect(live.v).toBe(5);
	});

	it('takes the version the server gives on reconnecting, even an older one', () => {
		live.start();
		connected(10);
		last().receive({ type: 'ack', ref: 'x', v: 11 });
		expect(live.v).toBe(11);
		// The server crashed before it saved version 11.
		last().drop();
		reconnectsAfter(1000);
		connected(10);
		expect(live.v).toBe(10);
		live.move('3').catch(() => {});
		expect(last().sent.at(-1)).toMatchObject({ type: 'move', move: '3', v: 10 });
	});

	it('stops for good when the server refuses the hello', () => {
		live.start();
		last().open();
		last().receive({ type: 'error', ref: 'hello', message: 'Your session has ended.' });
		expect(live.status).toBe('closed');
		expect(live.closed).toEqual({ reason: 'unauthorized', message: 'Your session has ended.' });
		vi.advanceTimersByTime(10 * 60_000);
		expect(sockets()).toBe(1);
	});

	it('stops for good when the table closes, and says why', () => {
		live.start();
		connected();
		last().receive({ type: 'closed', reason: 'restarting' });
		expect(live.phase).toBe('closed');
		expect(live.closed?.reason).toBe('restarting');
		expect(live.closed?.message).toMatch(/restarted/);
		last().drop(1000, 'restarting');
		vi.advanceTimersByTime(10 * 60_000);
		expect(sockets()).toBe(1);
	});

	it('does not fight another tab for the table, but can take it back', () => {
		live.start();
		connected();
		last().receive({ type: 'error', message: 'This table was opened somewhere else.' });
		expect(live.notice).toBe('');
		last().drop(1000, 'replaced');
		expect(live.closed?.reason).toBe('replaced');
		vi.advanceTimersByTime(10 * 60_000);
		expect(sockets()).toBe(1);
		live.resume();
		expect(sockets()).toBe(2);
		connected();
		expect(live.closed).toBeNull();
	});

	it('settles requests on ack and reject', async () => {
		live.start();
		const ws = connected();
		const ok = live.move('3');
		const bad = live.move('9');
		const [first, second] = ws.sent.slice(-2);
		expect(first).toMatchObject({ type: 'move', move: '3', v: 1 });
		expect(first.moveId).toBeTruthy();
		expect(second.moveId).not.toBe(first.moveId);
		ws.receive({ type: 'state', v: 2, phase: 'playing', seats: [], view: {}, legal: [] });
		ws.receive({ type: 'ack', ref: first.ref, v: 2 });
		ws.receive({ type: 'reject', ref: second.ref, v: 2, reason: 'illegal', message: 'No.' });
		await expect(ok).resolves.toBeUndefined();
		await expect(bad).rejects.toMatchObject({ reason: 'illegal', message: 'No.' });
	});

	it('fails waiting requests when the connection drops, and refuses new ones until it is back', async () => {
		live.start();
		connected();
		const waiting = live.move('3');
		last().drop();
		await expect(waiting).rejects.toBeInstanceOf(Rejected);
		await expect(waiting).rejects.toMatchObject({ reason: 'offline' });

		const sentBefore = last().sent.length;
		await expect(live.move('4')).rejects.toMatchObject({ reason: 'offline' });
		expect(last().sent.length).toBe(sentBefore);

		// Connected but not yet welcomed is not open either.
		reconnectsAfter(1000);
		last().open();
		await expect(live.send('ready')).rejects.toMatchObject({ reason: 'offline' });
		expect(last().types()).toEqual(['hello']);
		last().welcome();
		live.send('ready').catch(() => {});
		expect(last().types()).toEqual(['hello', 'ready']);
	});

	it('pings, and treats a connection that stops answering as dropped', () => {
		live.start();
		const ws = connected();
		vi.advanceTimersByTime(25_000);
		expect(ws.types().at(-1)).toBe('ping');
		ws.receive({ type: 'pong' });
		vi.advanceTimersByTime(24_999);
		expect(live.status).toBe('open');

		// The network dies: pings go unanswered, and the browser never
		// reports the socket closed.
		vi.advanceTimersByTime(1);
		expect(ws.types().at(-1)).toBe('ping');
		vi.advanceTimersByTime(9_999);
		expect(live.status).toBe('open');
		vi.advanceTimersByTime(1);
		expect(ws.closedByApp).toBe(true);
		expect(live.status).toBe('reconnecting');
		reconnectsAfter(1000);
	});

	it('reconnects at once when the network or the tab comes back', () => {
		live.start();
		connected();
		last().drop();
		for (const wait of [1, 2, 4]) {
			reconnectsAfter(wait * 1000);
			last().drop();
		}
		// The next try is 8 seconds off, but the network is back now.
		window.dispatchEvent(new Event('online'));
		expect(sockets()).toBe(5);
		last().drop();

		// A hidden tab waits; one shown again tries at once.
		setVisibility('hidden');
		expect(sockets()).toBe(5);
		setVisibility('visible');
		expect(sockets()).toBe(6);
		connected();

		// An open connection that comes back to view is checked with a ping.
		setVisibility('visible');
		expect(last().types().at(-1)).toBe('ping');
	});

	it('stops reconnecting once stopped', async () => {
		live.start();
		connected();
		const waiting = live.move('3');
		live.stop();
		await expect(waiting).rejects.toMatchObject({ reason: 'offline' });
		expect(last().closedByApp).toBe(true);
		window.dispatchEvent(new Event('online'));
		vi.advanceTimersByTime(10 * 60_000);
		expect(sockets()).toBe(1);
	});

	it('ignores a socket it has replaced', () => {
		live.start();
		const old = connected();
		last().drop();
		window.dispatchEvent(new Event('online'));
		connected(3);
		old.receive({ type: 'closed', reason: 'ended' });
		old.drop();
		expect(live.status).toBe('open');
		expect(live.closed).toBeNull();
	});

	it('drops a connection that is never welcomed, and tries again', () => {
		live.start();
		last().open();
		vi.advanceTimersByTime(WELCOME_TIMEOUT - 1);
		expect(live.status).toBe('connecting');
		vi.advanceTimersByTime(1);
		expect(last().closedByApp).toBe(true);
		expect(live.status).toBe('reconnecting');
		reconnectsAfter(1000);
		// A socket that never even opens is dropped the same way.
		vi.advanceTimersByTime(WELCOME_TIMEOUT);
		expect(last().closedByApp).toBe(true);
		reconnectsAfter(2000);
		connected();
		vi.advanceTimersByTime(WELCOME_TIMEOUT);
		expect(live.status).toBe('open');
	});

	it('says nothing about the table closing when this player leaves it', () => {
		live.start();
		connected();
		live.leaving();
		last().receive({ type: 'closed', reason: 'left' });
		expect(live.closed).toBeNull();
		expect(live.status).toBe('open');
		expect(last().closedByApp).toBe(true);
		last().drop(1000, 'left');
		vi.advanceTimersByTime(10 * 60_000);
		expect(sockets()).toBe(1);
	});

	it('says nothing either when the leave lands while reconnecting', () => {
		live.start();
		connected();
		live.leaving();
		last().drop();
		reconnectsAfter(1000);
		last().open();
		last().receive({ type: 'error', ref: 'hello', message: 'You no longer have a seat at this table.' });
		expect(live.closed).toBeNull();
		vi.advanceTimersByTime(10 * 60_000);
		expect(sockets()).toBe(2);
	});

	it('still says the table closed if leaving it failed', () => {
		live.start();
		connected();
		live.leaving();
		live.leaving(false);
		last().receive({ type: 'closed', reason: 'cancelled' });
		expect(live.closed?.reason).toBe('cancelled');
	});

	it('marks seats away, and back', () => {
		live.start();
		const ws = connected();
		const held = new Date(Date.now() + 60_000).toISOString();
		ws.receive({ type: 'presence', seat: 1, connected: false, heldUntil: held });
		expect(live.away[1]?.heldUntil).toBe(Date.parse(held));
		ws.receive({ type: 'presence', seat: 1, connected: true });
		expect(live.away[1]).toBeUndefined();
	});
});
