// Small text helpers shared by the screens.

import type { GameInfo, SeatInfo, Setup, TableSummary } from './api.ts';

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

/** What a slow game's pace is called. The limit is the server's slowMove. */
export const slowPace = 'Slow, 3 days a move';

const deadline = new Intl.DateTimeFormat(undefined, {
	weekday: 'short',
	day: 'numeric',
	month: 'short',
	hour: 'numeric',
	minute: '2-digit'
});

/** A time in the next few days: "Fri 2 Jan, 14:05". */
export function deadlineText(iso: string): string {
	return deadline.format(new Date(iso));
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

/**
 * What resigning does, for the dialog that asks. In a team game the
 * player's side loses. Otherwise it depends on how many other people are
 * still playing their own seats; bots, open seats and players already out
 * of the game don't count.
 */
export function resignOutcome(seats: SeatInfo[], me: number, teams = false): string {
	if (teams) return 'The game ends, and your team loses.';
	const others = seats.filter(
		(s) => s.seat !== me && s.kind !== 'bot' && s.kind !== 'open' && !s.out && !s.botPlaying
	);
	if (others.length >= 2)
		return 'You’re out of the game for good, and nobody plays your seat. The others play on, or the game ends with whoever is ahead winning.';
	if (others.length === 1) return `The game ends, and ${firstName(seatName(others[0]))} wins.`;
	return 'The game ends, and you lose.';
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

/** "5 min", "3 + 2": a time control as the setup shows it. */
export function clockLabel(c: Setup['clock']): string {
	if (!c) return 'No clock';
	const mins = Number.isInteger(c.initial / 60) ? `${c.initial / 60}` : (c.initial / 60).toFixed(1);
	return c.increment ? `${mins} + ${c.increment}` : `${mins} min`;
}

/** A table's settings as label and value rows, as the invite dialog lists them. */
export function setupRows(game: GameInfo | undefined, setup: Setup): [string, string][] {
	const rows: [string, string][] = [];
	if (!game || game.minPlayers !== game.maxPlayers) {
		rows.push(['Players', plural(setup.players, 'player')]);
	}
	for (const o of game?.options ?? []) {
		const v = setup.options?.[o.key] ?? o.default;
		rows.push([o.label, o.choices.find((c) => c.value === v)?.label ?? v]);
	}
	if (setup.clock) rows.push(['Clock', clockLabel(setup.clock)]);
	rows.push(['Pace', setup.pace === 'slow' ? slowPace : 'Live']);
	if (game?.bots) {
		rows.push(['Empty seats', setup.fillWithBots ? 'Fill with bots' : 'Wait for friends']);
	}
	return rows;
}

/** How a game ended, from the viewer's side: "You won", "Theo won", "Draw". */
export function resultText(
	r: { winners: number[]; reason: string },
	seats: SeatInfo[],
	me: number
): { title: string; detail: string } {
	const name = (w: number) => {
		const s = seats.find((x) => x.seat === w);
		return s ? seatName(s) : `Seat ${w + 1}`;
	};
	const others = r.winners.filter((w) => w !== me).map(name);
	let title: string;
	if (r.winners.length === 0) title = 'Draw';
	else if (!r.winners.includes(me)) title = `${listNames(others)} won`;
	else if (others.length) title = `You tied with ${listNames(others)}`;
	else title = 'You won';
	const detail: Record<string, string> = {
		resigned: 'by resignation',
		timeout: 'on time',
		draw: 'by agreement',
		left: 'after a player left'
	};
	return { title, detail: detail[r.reason] ?? '' };
}

/**
 * What the side panel says to a player whose seat is no longer theirs to
 * play: they left or resigned from a game that went on without them, or
 * resigned from one where a bot plays on (games from before seats left
 * play). Null while they are still in the game.
 */
export function outOfGame(seat: SeatInfo | undefined): { title: string; detail: string } | null {
	if (seat?.out)
		return {
			title: seat.resigned ? 'You resigned' : 'You left the game',
			detail: 'The game goes on without you.'
		};
	if (seat?.botPlaying)
		return { title: 'You resigned', detail: 'A bot plays the rest of the game in your seat.' };
	return null;
}
