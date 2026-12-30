// The server's JSON API, under /api. Members are known by their session
// cookie; guests by a guest token per table, kept in this browser.

import { storage } from './storage.ts';

export type Relation = 'none' | 'self' | 'friend' | 'sent' | 'received';

export interface Account {
	id: number;
	handle: string;
	name: string;
	avatarColour: string;
	email: string;
}

export interface Me extends Account {
	playCounts: Record<string, number>;
	badges: { friendRequests: number; invites: number };
}

export interface Profile {
	id: number;
	handle: string;
	name: string;
	avatarColour: string;
	relation?: Relation;
}

export interface Friend extends Profile {
	online: boolean;
	/** The game a friend is at a table for; table is set when you're there too. */
	playing?: { game: string; gameName: string; table?: string };
	lastSeenAt: string;
	since: string;
}

export interface FriendRequest {
	id: number;
	createdAt: string;
	user: Profile;
}

export interface Group {
	id: number;
	name: string;
	colour: string;
	memberIds: number[];
	createdAt: string;
}

export type InviteStatus = 'pending' | 'accepted' | 'declined';

export interface Invite {
	id: number;
	table: string;
	game: string;
	gameName: string;
	status: InviteStatus;
	createdAt: string;
	from: Profile;
	to: Profile;
}

export interface Choice {
	value: string;
	label: string;
}

export interface GameOption {
	key: string;
	label: string;
	choices: Choice[];
	default: string;
}

export interface GameInfo {
	id: string;
	name: string;
	kind: string;
	minPlayers: number;
	maxPlayers: number;
	options: GameOption[];
	bots: boolean;
	draws: boolean;
	/** Played in partnerships, where a player who leaves loses for their partner too. */
	teams?: boolean;
}

export type Pace = 'live' | 'slow';

export interface Setup {
	players: number;
	fillWithBots: boolean;
	pace: Pace;
	clock?: { initial: number; increment: number } | null;
	options: Record<string, string>;
}

export type Phase = 'lobby' | 'playing' | 'finished' | 'closed';

export interface SeatInfo {
	seat: number;
	kind: 'open' | 'member' | 'guest' | 'bot';
	name?: string;
	handle?: string;
	userId?: number;
	colour?: string;
	host?: boolean;
	ready: boolean;
	connected: boolean;
	/** A bot plays the seat for a player who resigned, in games from before seats left play. */
	botPlaying?: boolean;
	/** The player resigned, rather than left. */
	resigned?: boolean;
	/** The player left or resigned from a game, which played on without them. */
	out?: boolean;
}

export interface TableSummary {
	slug: string;
	game: string;
	phase: Phase;
	setup: Setup;
	seats: SeatInfo[];
	openSeats: number;
	v: number;
	toMove?: number[];
	/** When a slow game's time for the move runs out, as an ISO time. */
	moveBy?: string;
	yourSeat?: number;
}

export interface TableResponse {
	slug: string;
	link: string;
	seat: number;
	/** A guest's pass for this table; members have none. */
	token?: string;
	table: TableSummary;
}

export interface SessionInfo {
	id: number;
	device: string;
	createdAt: string;
	lastUsedAt: string;
	current: boolean;
}

/** An error the server explained, or a network failure (status 0). */
export class ApiError extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		message: string,
		/** The request field at fault, for form errors. */
		readonly field?: string
	) {
		super(message);
	}
}

// Guest tokens ---------------------------------------------------------------

const guestKey = (slug: string) => `nightlight.guest.${slug}`;

/** Guest passes, by table, for tables this browser joined as a guest. */
export const guestTokens = {
	get(slug: string): string | null {
		return storage.get(guestKey(slug));
	},
	set(slug: string, token: string) {
		storage.set(guestKey(slug), token);
	},
	remove(slug: string) {
		storage.remove(guestKey(slug));
	},
	/** Slugs of the tables this browser holds a guest pass for. */
	slugs(): string[] {
		return storage
			.keys()
			.filter((key) => key.startsWith('nightlight.guest.'))
			.map((key) => key.slice('nightlight.guest.'.length));
	}
};

// Requests -------------------------------------------------------------------

interface RequestOptions {
	method?: string;
	body?: unknown;
	/** Send this table's guest pass, if the browser has one. */
	guestFor?: string;
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
	const headers: Record<string, string> = { Accept: 'application/json' };
	if (opts.body !== undefined) headers['Content-Type'] = 'application/json';
	const token = opts.guestFor ? guestTokens.get(opts.guestFor) : null;
	if (token) headers.Authorization = `Guest ${token}`;
	try {
		return await send<T>(path, opts, headers);
	} catch (e) {
		// The server doesn't fall back to the session cookie for a pass that
		// has expired, so drop the pass and ask once more without it.
		if (!(token && opts.guestFor && e instanceof ApiError && e.code === 'bad_guest_token')) throw e;
		guestTokens.remove(opts.guestFor);
		delete headers.Authorization;
		return send<T>(path, opts, headers);
	}
}

async function send<T>(
	path: string,
	opts: RequestOptions,
	headers: Record<string, string>
): Promise<T> {
	let res: Response;
	try {
		res = await fetch(`/api${path}`, {
			method: opts.method ?? 'GET',
			headers,
			body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
			credentials: 'same-origin'
		});
	} catch {
		throw new ApiError(0, 'offline', "Can't reach Nightlight. Check your connection and try again.");
	}
	if (res.status === 204) return undefined as T;
	const data: unknown = await res.json().catch(() => null);
	if (!res.ok) {
		const e = (data as { error?: { code?: string; message?: string; field?: string } } | null)
			?.error;
		throw new ApiError(
			res.status,
			e?.code ?? 'internal',
			e?.message ?? 'Something went wrong on our side.',
			e?.field
		);
	}
	return data as T;
}

const enc = encodeURIComponent;

export const api = {
	// Accounts
	signup: (body: { email: string; password: string; name: string; handle: string }) =>
		request<{ user: Account }>('/auth/signup', { method: 'POST', body }),
	login: (body: { login: string; password: string }) =>
		request<{ user: Account }>('/auth/login', { method: 'POST', body }),
	logout: () => request<void>('/auth/logout', { method: 'POST' }),
	forgotPassword: (email: string) =>
		request<void>('/auth/forgot-password', { method: 'POST', body: { email } }),
	resetPassword: (code: string, password: string) =>
		request<{ user: Account }>('/auth/reset-password', {
			method: 'POST',
			body: { code, password }
		}),
	changePassword: (currentPassword: string, newPassword: string) =>
		request<void>('/auth/change-password', {
			method: 'POST',
			body: { currentPassword, newPassword }
		}),
	sessions: () => request<SessionInfo[]>('/auth/sessions'),
	endSession: (id: number) => request<void>(`/auth/sessions/${id}`, { method: 'DELETE' }),

	me: () => request<Me>('/me'),
	updateMe: (body: Partial<Pick<Account, 'name' | 'handle' | 'avatarColour'>>) =>
		request<Account>('/me', { method: 'PATCH', body }),
	deleteMe: (password: string) => request<void>('/me', { method: 'DELETE', body: { password } }),

	// People and friends
	searchUsers: (q: string) => request<Profile[]>(`/users/search?q=${enc(q)}`),
	friendLink: (handle: string) => request<Profile>(`/add/${enc(handle)}`),
	friends: () => request<Friend[]>('/friends'),
	removeFriend: (userId: number) => request<void>(`/friends/${userId}`, { method: 'DELETE' }),
	friendRequests: () => request<{ received: FriendRequest[]; sent: FriendRequest[] }>('/friend-requests'),
	sendFriendRequest: (handle: string) =>
		request<Profile>('/friend-requests', { method: 'POST', body: { handle } }),
	acceptFriendRequest: (id: number) =>
		request<Profile>(`/friend-requests/${id}/accept`, { method: 'POST' }),
	declineFriendRequest: (id: number) =>
		request<void>(`/friend-requests/${id}/decline`, { method: 'POST' }),
	cancelFriendRequest: (id: number) => request<void>(`/friend-requests/${id}`, { method: 'DELETE' }),

	groups: () => request<Group[]>('/groups'),
	createGroup: (body: { name: string; colour?: string; memberIds?: number[] }) =>
		request<Group>('/groups', { method: 'POST', body }),
	updateGroup: (id: number, body: { name?: string; colour?: string }) =>
		request<Group>(`/groups/${id}`, { method: 'PATCH', body }),
	deleteGroup: (id: number) => request<void>(`/groups/${id}`, { method: 'DELETE' }),
	addGroupMembers: (id: number, userIds: number[]) =>
		request<Group>(`/groups/${id}/members`, { method: 'POST', body: { userIds } }),
	removeGroupMember: (id: number, userId: number) =>
		request<void>(`/groups/${id}/members/${userId}`, { method: 'DELETE' }),

	// Invites waiting for you
	invites: () => request<Invite[]>('/invites'),
	acceptInvite: (id: number) => request<TableResponse>(`/invites/${id}/accept`, { method: 'POST' }),
	declineInvite: (id: number) => request<void>(`/invites/${id}/decline`, { method: 'POST' }),
	withdrawInvite: (id: number) => request<void>(`/invites/${id}`, { method: 'DELETE' }),

	// Games and tables
	games: () => request<GameInfo[]>('/games'),
	createTable: (body: { game: string; setup: Partial<Setup>; name?: string; seat?: number }) =>
		request<TableResponse>('/tables', { method: 'POST', body }),
	myTables: () => request<TableSummary[]>('/tables/mine'),
	table: async (slug: string) => {
		const pass = guestTokens.get(slug);
		const t = await request<TableSummary>(`/tables/${enc(slug)}`, { guestFor: slug });
		if (!pass || t.yourSeat != null) return t;
		// The server reads a pass that has expired as no one at all, even for
		// a member. A pass that seats nobody is no use: drop it, and ask again
		// in case the session cookie has a seat here.
		guestTokens.remove(slug);
		return request<TableSummary>(`/tables/${enc(slug)}`);
	},
	configureTable: (slug: string, setup: Partial<Setup>) =>
		request<TableSummary>(`/tables/${enc(slug)}`, {
			method: 'PATCH',
			body: { setup },
			guestFor: slug
		}),
	cancelTable: (slug: string) =>
		request<void>(`/tables/${enc(slug)}`, { method: 'DELETE', guestFor: slug }),
	joinTable: (slug: string, body: { name?: string; seat?: number } = {}) =>
		request<TableResponse>(`/tables/${enc(slug)}/join`, {
			method: 'POST',
			body,
			guestFor: slug
		}),
	leaveTable: (slug: string) =>
		request<void>(`/tables/${enc(slug)}/leave`, { method: 'POST', guestFor: slug }),
	/** Takes a player's seat back before the start, as the host. */
	removePlayer: (slug: string, seat: number, name: string) =>
		request<void>(`/tables/${enc(slug)}/remove`, {
			method: 'POST',
			body: { seat, name },
			guestFor: slug
		}),
	startTable: (slug: string) =>
		request<void>(`/tables/${enc(slug)}/start`, { method: 'POST', guestFor: slug }),
	tableInvites: (slug: string) => request<Invite[]>(`/tables/${enc(slug)}/invites`),
	inviteToTable: (slug: string, body: { userIds?: number[]; groupIds?: number[] }) =>
		request<Invite[]>(`/tables/${enc(slug)}/invites`, { method: 'POST', body })
};

/** Keeps the guest pass a table reply carries, for the table's later requests. */
export function keepGuestToken(res: TableResponse): TableResponse {
	if (res.token) guestTokens.set(res.slug, res.token);
	return res;
}
