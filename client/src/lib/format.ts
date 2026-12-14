// Small text helpers shared by the screens.

import type { GameInfo, SeatInfo, TableSummary } from './api.ts';

/** Up to two initials for an avatar: "Mira Okafor" → "MO". */
export function initials(name: string): string {
	const words = name.trim().split(/\s+/).filter(Boolean);
	const letters = words.length > 1 ? [words[0], words[words.length - 1]] : words;
	return letters
		.map((w) => [...w][0] ?? '')
		.join('')
		.toUpperCase();
}

/** The first word of a name, for short lists: "Theo Brandt" → "Theo". */
export function firstName(name: string): string {
	return name.trim().split(/\s+/)[0] ?? name;
}

/** "Theo", "Theo and Ana", "Theo, Ana and Sam". */
export function listNames(names: string[]): string {
	if (names.length <= 1) return names.join('');
	return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
}

/** "2 players", "2–6 players", "1 player". */
export function playersLabel(g: Pick<GameInfo, 'minPlayers' | 'maxPlayers'>): string {
	if (g.minPlayers === g.maxPlayers) return plural(g.minPlayers, 'player');
	return `${g.minPlayers}–${g.maxPlayers} players`;
}

export function plural(n: number, word: string, many = `${word}s`): string {
	return `${n} ${n === 1 ? word : many}`;
}

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

/** "2 hours ago", "yesterday", "last week". */
export function ago(iso: string, now = Date.now()): string {
	const secs = (new Date(iso).getTime() - now) / 1000;
	const abs = Math.abs(secs);
	if (abs < 60) return 'just now';
	if (abs < 3600) return rtf.format(Math.round(secs / 60), 'minute');
	if (abs < 86400) return rtf.format(Math.round(secs / 3600), 'hour');
	if (abs < 7 * 86400) return rtf.format(Math.round(secs / 86400), 'day');
	if (abs < 30 * 86400) return rtf.format(Math.round(secs / (7 * 86400)), 'week');
	if (abs < 365 * 86400) return rtf.format(Math.round(secs / (30 * 86400)), 'month');
	return rtf.format(Math.round(secs / (365 * 86400)), 'year');
}

/** The people at a table other than you, by first name. Bots are left out. */
export function otherPlayers(t: TableSummary): string[] {
	return t.seats
		.filter((s) => s.seat !== t.yourSeat && (s.kind === 'member' || s.kind === 'guest'))
		.map((s) => firstName(s.name ?? ''));
}

/** A seat's name as players see it. */
export function seatName(s: SeatInfo): string {
	if (s.kind === 'open') return 'Open seat';
	return s.name || (s.kind === 'bot' ? 'Bot' : 'Guest');
}

/** The address of a table's link, as it is shown and copied. */
export function tableLink(slug: string): string {
	return `${location.origin}/t/${slug}`;
}

/** A link with its scheme dropped, for showing: "nightlight.games/t/rosy-wren-51". */
export function bareLink(url: string): string {
	return url.replace(/^https?:\/\//, '');
}

/**
 * Reads a table code from what someone typed: a bare slug like
 * "amber-otter-42" or a whole link to it.
 */
export function parseTableCode(input: string): string | null {
	const s = input.trim();
	const m = /\/t\/([a-z0-9-]+)/i.exec(s) ?? /^([a-z0-9]+(?:-[a-z0-9]+)*)$/i.exec(s);
	return m ? m[1].toLowerCase() : null;
}

/** What a friend is up to: "Online · in Chess", or when they were last seen. */
export function friendStatus(
	f: { online: boolean; playing?: { gameName: string; table?: string }; lastSeenAt: string },
	long = false
): string {
	if (!f.online) {
		// A friend who has never been online has no real last-seen time.
		const seen = new Date(f.lastSeenAt);
		return seen.getFullYear() > 2000 ? `Last seen ${ago(f.lastSeenAt)}` : 'Offline';
	}
	if (!f.playing) return 'Online';
	if (long && f.playing.table) return `Online · playing ${f.playing.gameName} with you`;
	return long ? `Online · in a ${f.playing.gameName} game` : `Online · in ${f.playing.gameName}`;
}
