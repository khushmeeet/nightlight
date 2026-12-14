// App-wide state: who is using the app, and the member data several
// screens share. Member data is refetched when the server's event stream
// says it changed, and in full after the stream reconnects.

import {
	api,
	ApiError,
	guestTokens,
	type Friend,
	type FriendRequest,
	type GameInfo,
	type Group,
	type Invite,
	type Me,
	type TableSummary
} from './api.ts';

/** Something fetched from the API, loaded on first use and refreshed on change. */
export class Resource<T> {
	value = $state<T | undefined>(undefined);
	error = $state<ApiError | null>(null);
	loading = $state(false);
	#pending: Promise<void> | null = null;
	#again = false;

	constructor(private fetcher: () => Promise<T>) {}

	/** Loads the value unless it has been loaded already. */
	load(): Promise<void> {
		if (this.value !== undefined) return Promise.resolve();
		return this.refresh();
	}

	/** Fetches the value again. A refresh asked for mid-flight runs once more after it. */
	refresh(): Promise<void> {
		if (this.#pending) {
			this.#again = true;
			return this.#pending;
		}
		this.loading = true;
		this.#pending = (async () => {
			do {
				this.#again = false;
				try {
					this.value = await this.fetcher();
					this.error = null;
				} catch (e) {
					this.error =
						e instanceof ApiError ? e : new ApiError(0, 'internal', 'Something went wrong.');
				}
			} while (this.#again);
			this.loading = false;
			this.#pending = null;
		})();
		return this.#pending;
	}

	/** Refreshes the value only if something has loaded it. */
	refreshIfLoaded() {
		if (this.value !== undefined || this.#pending) void this.refresh();
	}

	reset() {
		this.value = undefined;
		this.error = null;
	}
}

/**
 * The server's events, for screens that watch one thing closely, such as
 * the invite dialog watching its invites. Each is an Event of the server's
 * type: friends, friend-requests or invites.
 */
export const serverEvents = new EventTarget();

const guestNameKey = 'nightlight.guestName';
const welcomedKey = 'nightlight.welcomed';

class Session {
	/** The signed-in member, or null for a guest. */
	me = $state<Me | null>(null);
	/** Whether the first check for a session has finished. */
	ready = $state(false);
	/** The name a guest plays under, kept on this device. */
	guestName = $state('');

	#events: EventSource | null = null;

	get member(): boolean {
		return this.me !== null;
	}

	/** The name this person plays under. */
	get displayName(): string {
		return this.me?.name ?? this.guestName;
	}

	async init() {
		this.guestName = localStorage.getItem(guestNameKey) || newGuestName();
		localStorage.setItem(guestNameKey, this.guestName);
		await this.refreshMe();
		this.ready = true;
	}

	async refreshMe() {
		try {
			this.signedIn(await api.me());
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) this.signedOut();
			else if (!this.ready) this.signedOut();
		}
	}

	setGuestName(name: string) {
		name = name.trim().replace(/\s+/g, ' ').slice(0, 40);
		if (!name) return;
		this.guestName = name;
		localStorage.setItem(guestNameKey, name);
	}

	/** Called with the member after signing in, signing up or loading /me. */
	signedIn(me: Me) {
		const changed = this.me?.id !== me.id;
		this.me = me;
		if (changed) {
			resetMemberData();
			this.#listen();
		}
	}

	async signOut() {
		try {
			await api.logout();
		} finally {
			this.signedOut();
		}
	}

	signedOut() {
		this.me = null;
		this.#events?.close();
		this.#events = null;
		resetMemberData();
	}

	get welcomed(): boolean {
		return localStorage.getItem(welcomedKey) === '1';
	}

	markWelcomed() {
		localStorage.setItem(welcomedKey, '1');
	}

	/** Opens the event stream, which keeps a member shown online and says what changed. */
	#listen() {
		this.#events?.close();
		const es = new EventSource('/api/events');
		let dropped = false;
		es.onopen = () => {
			// Events may have been missed while the stream was down.
			if (dropped) refreshAll();
			dropped = false;
		};
		es.onerror = () => {
			dropped = true;
			// A closed stream won't retry: usually the session has ended.
			if (es.readyState === EventSource.CLOSED) void this.refreshMe();
		};
		es.onmessage = (ev: MessageEvent<string>) => {
			let type: string;
			try {
				type = (JSON.parse(ev.data) as { type: string }).type;
			} catch {
				return;
			}
			serverEvents.dispatchEvent(new Event(type));
			switch (type) {
				case 'friends':
					friends.refreshIfLoaded();
					break;
				case 'friend-requests':
					friendRequests.refreshIfLoaded();
					friends.refreshIfLoaded();
					void this.refreshMe();
					break;
				case 'invites':
					invites.refreshIfLoaded();
					myTables.refreshIfLoaded();
					void this.refreshMe();
					break;
			}
		};
		this.#events = es;
	}
}

function newGuestName(): string {
	return `Guest ${1000 + Math.floor(Math.random() * 9000)}`;
}

export const session = new Session();

// Shared data ----------------------------------------------------------------

export const games = new Resource<GameInfo[]>(() => api.games());
export const friends = new Resource<Friend[]>(() => api.friends());
export const groups = new Resource<Group[]>(() => api.groups());
export const friendRequests = new Resource<{ received: FriendRequest[]; sent: FriendRequest[] }>(
	() => api.friendRequests()
);
export const invites = new Resource<Invite[]>(() => api.invites());

/** Your games: a member's running tables, or the tables a guest joined on this device. */
export const myTables = new Resource<TableSummary[]>(async () => {
	if (session.member) return api.myTables();
	const found = await Promise.all(
		guestTokens.slugs().map(async (slug) => {
			try {
				return await api.table(slug);
			} catch (e) {
				if (e instanceof ApiError && e.status === 404) guestTokens.remove(slug);
				return null;
			}
		})
	);
	return found.filter(
		(t): t is TableSummary => t !== null && t.yourSeat !== undefined && t.phase !== 'closed'
	);
});

function resetMemberData() {
	for (const r of [friends, groups, friendRequests, invites]) r.reset();
	myTables.reset();
}

/** Refetches everything already loaded, as after missing events. */
export function refreshAll() {
	for (const r of [friends, groups, friendRequests, invites, myTables]) r.refreshIfLoaded();
	if (session.member) void session.refreshMe();
}
