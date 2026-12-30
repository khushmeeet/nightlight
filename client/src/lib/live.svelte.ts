// The live connection to a table: one WebSocket that says hello, keeps
// the table's latest lobby or game state, and reconnects by itself when
// it drops. Requests resolve on the server's ack and fail on its reject.

import { guestTokens, type Phase, type SeatInfo, type Setup } from './api.ts';

export interface Result {
	winners: number[];
	scores?: number[];
	/** finished, resigned, timeout, draw or left */
	reason: string;
}

export interface Lobby {
	v: number;
	setup: Setup;
	seats: SeatInfo[];
	openSeats: number;
	canStart: boolean;
}

export interface GameState<View = unknown> {
	v: number;
	phase: Phase;
	seat: number;
	seats: SeatInfo[];
	view: View;
	toMove: number[];
	/**
	 * Set while the game keeps secret who is to move: toMove is then you
	 * or nobody.
	 */
	turnsHidden?: boolean;
	/**
	 * When a slow game's time for the move runs out, as an ISO time: yours
	 * if you are to move, or else the first of the others', unless turns
	 * are hidden.
	 */
	moveBy?: string;
	legal: string[];
	/**
	 * v is the version the move made: it changes only with a new move. Of a
	 * move someone else made while turns were hidden, seat is -1 and move
	 * empty.
	 */
	lastMove?: { seat: number; move: string; v: number };
	result?: Result;
}

export interface Clock {
	/** Milliseconds left per seat when the message arrived. */
	left: number[];
	running: number[];
	/** performance.now() when the message arrived; clocks count down from it. */
	at: number;
}

export interface Away {
	/** When the seat's hold ends, as Date.now() time, if it is held. */
	heldUntil?: number;
}

export type Status = 'connecting' | 'open' | 'reconnecting' | 'closed';

type ClockMsg = { type: 'clock'; left: number[]; running: number[] | null };

/** Everything the server sends down a table's socket. */
type ServerMsg =
	| { type: 'welcome'; v: number; game: string; seat: number; host: boolean; phase: Phase }
	| ({ type: 'lobby' } & Lobby)
	| ({ type: 'state'; clock?: Omit<ClockMsg, 'type'> } & GameState)
	| ClockMsg
	| { type: 'presence'; seat: number; connected: boolean; heldUntil?: string }
	| {
			type: 'offer';
			kind: 'draw' | 'rematch';
			status: 'open' | 'declined' | 'accepted';
			from: number;
			slug?: string;
			token?: string;
	  }
	| { type: 'game-over'; v: number; result: Result }
	| { type: 'ack'; ref?: string; v: number }
	| { type: 'reject'; ref?: string; v: number; reason: string; message: string }
	| { type: 'closed'; reason: string }
	| { type: 'error'; ref?: string; message: string }
	| { type: 'pong' };

type Pending = { resolve: () => void; reject: (e: Error) => void };

/** How long a new connection may take to be welcomed before it is dropped. */
export const WELCOME_TIMEOUT = 15_000;

/** Why a table connection ended for good. */
const closedReasons: Record<string, string> = {
	cancelled: 'The host cancelled this table.',
	removed: 'The host took back your seat. You can join again with the link.',
	expired: 'This table waited too long and closed.',
	abandoned: 'Everyone left, so this game ended.',
	ended: 'This game has ended.',
	not_found: 'This table is gone, or you no longer have a seat at it.',
	restarting: 'Nightlight restarted, and guest tables could not be kept.',
	crashed: 'Something went wrong on our side, and this game had to end.',
	unauthorized: 'Your pass for this table has run out. Join it again from the link.',
	replaced: 'This table is open in another tab or on another device.'
};

export class Rejected extends Error {
	constructor(
		readonly reason: string,
		message: string
	) {
		super(message);
	}
}

export class TableLive {
	readonly slug: string;

	status = $state<Status>('connecting');
	/** Set once the table has ended for this player; no more reconnects. */
	closed = $state<{ reason: string; message: string } | null>(null);
	game = $state('');
	seat = $state(-1);
	host = $state(false);
	phase = $state<Phase>('lobby');
	v = $state(0);
	lobby = $state<Lobby | null>(null);
	state = $state<GameState | null>(null);
	clock = $state<Clock | null>(null);
	away = $state<Record<number, Away>>({});
	draw = $state<{ from: number } | null>(null);
	rematch = $state<{ slug: string; from: number } | null>(null);
	/** A message from the server worth showing, such as being replaced. */
	notice = $state('');

	#ws: WebSocket | null = null;
	#refs = 0;
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- request bookkeeping, never rendered
	#pending = new Map<string, Pending>();
	#retry = 0;
	#retryTimer: ReturnType<typeof setTimeout> | undefined;
	#pingTimer: ReturnType<typeof setInterval> | undefined;
	#pongTimer: ReturnType<typeof setTimeout> | undefined;
	#welcomeTimer: ReturnType<typeof setTimeout> | undefined;
	#stopped = false;
	/** Set while this player leaves on purpose; see leaving(). */
	#leaving = false;

	constructor(slug: string) {
		this.slug = slug;
	}

	/** Opens the connection and keeps it open until stop(). */
	start() {
		this.#stopped = false;
		window.addEventListener('online', this.#wake);
		document.addEventListener('visibilitychange', this.#wake);
		this.#connect();
	}

	stop() {
		this.#stopped = true;
		window.removeEventListener('online', this.#wake);
		document.removeEventListener('visibilitychange', this.#wake);
		clearTimeout(this.#retryTimer);
		this.#teardown();
		this.#failPending('Left the table.');
	}

	/**
	 * Says this player is leaving or cancelling the table. The server then
	 * ends the connection with a closed message, which would otherwise
	 * show "This table has closed" for a moment before the page moves on.
	 * While leaving, that message only stops the connection. Call
	 * leaving(false) if the request to leave fails.
	 */
	leaving(on = true) {
		this.#leaving = on;
	}

	/** Sends a request; resolves on ack and throws Rejected on reject. */
	send(type: string, extra: Record<string, unknown> = {}): Promise<void> {
		const ws = this.#ws;
		if (!ws || ws.readyState !== WebSocket.OPEN || this.status !== 'open') {
			return Promise.reject(new Rejected('offline', 'Reconnecting. Try again in a moment.'));
		}
		const ref = String(++this.#refs);
		ws.send(JSON.stringify({ type, ref, v: this.v, ...extra }));
		return new Promise((resolve, reject) => this.#pending.set(ref, { resolve, reject }));
	}

	move(move: string) {
		const moveId = crypto.randomUUID?.() ?? `${Date.now()}-${Math.random()}`;
		return this.send('move', { move, moveId });
	}

	/** The seats as last heard, from the game or the lobby. */
	get seats(): SeatInfo[] {
		return this.state?.seats ?? this.lobby?.seats ?? [];
	}

	#wake = () => {
		if (this.#stopped || this.closed) return;
		if (document.visibilityState === 'hidden') return;
		if (this.status === 'reconnecting') {
			clearTimeout(this.#retryTimer);
			this.#connect();
		} else if (this.status === 'open') {
			this.#ping();
		}
	};

	#connect() {
		this.#teardown();
		const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
		const ws = new WebSocket(`${proto}//${location.host}/api/tables/${encodeURIComponent(this.slug)}/live`);
		this.#ws = ws;
		let welcomed = false;
		// A connection that opens but is never welcomed, or never opens,
		// would leave the table on "Opening the table…" for good: drop it
		// and try again, as for any other lost connection.
		this.#welcomeTimer = setTimeout(() => this.#lost(ws, ''), WELCOME_TIMEOUT);

		ws.onopen = () => {
			// Members are known by their cookie; guests send their pass.
			const token = guestTokens.get(this.slug);
			ws.send(JSON.stringify({ type: 'hello', ref: 'hello', ...(token ? { token } : {}) }));
		};
		ws.onmessage = (e) => {
			let m: ServerMsg;
			try {
				m = JSON.parse(e.data as string) as ServerMsg;
			} catch {
				return;
			}
			if (m.type === 'welcome') {
				welcomed = true;
				clearTimeout(this.#welcomeTimer);
				this.#retry = 0;
			}
			if (m.type === 'error' && !welcomed) {
				// A hello the server refused: the pass is bad or has run out,
				// or the seat is gone. While leaving, that is only the leave
				// having landed during a reconnect.
				if (this.#leaving) {
					this.stop();
					return;
				}
				this.#end('unauthorized', m.message);
				return;
			}
			this.#onMessage(m);
		};
		ws.onclose = (e) => this.#lost(ws, e.reason);
	}

	/** Handles ws going, with the reason the server closed it, if any. */
	#lost(ws: WebSocket, reason: string) {
		if (this.#ws !== ws) return;
		this.#teardown();
		this.#failPending('The connection dropped.');
		if (this.#stopped || this.closed) return;
		if (reason === 'replaced') {
			// Opened elsewhere; taking it back at once would fight that tab.
			this.#end('replaced');
			return;
		}
		this.status = 'reconnecting';
		// 1, 2, 4… up to 30 seconds, with some spread so a restart
		// isn't met by everyone at once.
		const wait = Math.min(30, 2 ** this.#retry) * 1000 * (0.75 + Math.random() / 2);
		this.#retry++;
		this.#retryTimer = setTimeout(() => this.#connect(), wait);
	}

	#teardown() {
		clearInterval(this.#pingTimer);
		clearTimeout(this.#pongTimer);
		clearTimeout(this.#welcomeTimer);
		const ws = this.#ws;
		this.#ws = null;
		if (ws) {
			ws.onopen = ws.onmessage = ws.onclose = null;
			if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) ws.close();
		}
	}

	#ping() {
		const ws = this.#ws;
		if (!ws || ws.readyState !== WebSocket.OPEN) return;
		ws.send(JSON.stringify({ type: 'ping' }));
		clearTimeout(this.#pongTimer);
		// No pong in 10 seconds: the connection is dead, even if the
		// browser hasn't noticed. It is dropped now rather than when the
		// browser says it has closed, which on a dead network can take a
		// minute or more.
		this.#pongTimer = setTimeout(() => this.#lost(ws, ''), 10_000);
	}

	#failPending(message: string) {
		for (const p of this.#pending.values()) p.reject(new Rejected('offline', message));
		this.#pending.clear();
	}

	/** Takes the table back after it was opened somewhere else. */
	resume() {
		if (this.closed?.reason !== 'replaced') return;
		this.closed = null;
		this.status = 'connecting';
		this.#connect();
	}

	#end(reason: string, message?: string) {
		this.closed = {
			reason,
			message: message || closedReasons[reason] || 'This table has closed.'
		};
		this.status = 'closed';
		this.#teardown();
		this.#failPending(this.closed.message);
	}

	#settle(ref: string | undefined, err?: Rejected) {
		if (!ref) return;
		const p = this.#pending.get(ref);
		if (!p) return;
		this.#pending.delete(ref);
		if (err) p.reject(err);
		else p.resolve();
	}

	#onMessage(m: ServerMsg) {
		if ('v' in m && m.v > this.v) this.v = m.v;
		switch (m.type) {
			case 'welcome':
				this.game = m.game;
				this.seat = m.seat;
				this.host = m.host;
				this.phase = m.phase;
				this.v = m.v;
				this.draw = null;
				this.away = {};
				this.status = 'open';
				clearInterval(this.#pingTimer);
				this.#pingTimer = setInterval(() => this.#ping(), 25_000);
				break;
			case 'lobby':
				this.phase = 'lobby';
				this.lobby = { v: m.v, setup: m.setup, seats: m.seats, openSeats: m.openSeats, canStart: m.canStart };
				break;
			case 'state':
				this.phase = m.phase;
				this.state = m;
				if (m.clock) this.#setClock(m.clock);
				else if (m.phase !== 'playing') this.clock = this.clock && { ...this.clock, running: [] };
				// Seats that came back are no longer away.
				for (const s of m.seats) {
					if (s.connected && this.away[s.seat]) delete this.away[s.seat];
				}
				break;
			case 'clock':
				this.#setClock(m);
				break;
			case 'presence': {
				const seats = this.state?.seats ?? this.lobby?.seats;
				const s = seats?.find((x) => x.seat === m.seat);
				if (s) s.connected = m.connected;
				if (m.connected) delete this.away[m.seat];
				else
					this.away[m.seat] = {
						heldUntil: m.heldUntil ? Date.parse(m.heldUntil) : this.away[m.seat]?.heldUntil
					};
				break;
			}
			case 'offer':
				if (m.kind === 'draw') this.draw = m.status === 'open' ? { from: m.from } : null;
				if (m.kind === 'rematch' && m.slug) {
					if (m.token) guestTokens.set(m.slug, m.token);
					this.rematch = { slug: m.slug, from: m.from };
				}
				break;
			case 'game-over':
				this.phase = 'finished';
				this.draw = null;
				if (this.state) this.state.result = m.result;
				if (this.clock) this.clock = { ...this.clock, running: [] };
				break;
			case 'ack':
				this.#settle(m.ref);
				break;
			case 'reject':
				this.#settle(m.ref, new Rejected(m.reason, m.message));
				break;
			case 'closed':
				if (this.#leaving) {
					this.stop();
					break;
				}
				this.phase = 'closed';
				this.#end(m.reason);
				break;
			case 'pong':
				clearTimeout(this.#pongTimer);
				break;
			case 'error':
				if (m.ref) this.#settle(m.ref, new Rejected('error', m.message));
				else if (!/somewhere else/.test(m.message)) this.notice = m.message;
				break;
		}
	}

	#setClock(c: Omit<ClockMsg, 'type'>) {
		this.clock = { left: c.left, running: c.running ?? [], at: performance.now() };
	}
}

/** Milliseconds left on seat's clock at performance time now. */
export function clockLeft(c: Clock, seat: number, now: number): number {
	const left = c.left[seat] ?? 0;
	return Math.max(0, c.running.includes(seat) ? left - (now - c.at) : left);
}

/** 4:05, or 0:09.3 in the last ten seconds. */
export function formatClock(ms: number): string {
	if (ms < 10_000) return `0:0${(Math.floor(ms / 100) / 10).toFixed(1)}`;
	const s = Math.ceil(ms / 1000);
	const h = Math.floor(s / 3600);
	const m = Math.floor((s % 3600) / 60);
	const sec = String(s % 60).padStart(2, '0');
	return h ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
}
