import { describe, expect, it } from 'vitest';
import type { GameInfo, SeatInfo, Setup, TableSummary } from './api.ts';
import {
	ago,
	bareLink,
	clockLabel,
	firstName,
	friendStatus,
	initials,
	listNames,
	otherPlayers,
	outOfGame,
	parseTableCode,
	playersLabel,
	plural,
	resignOutcome,
	resultText,
	seatName,
	setupRows
} from './format.ts';

const seat = (n: number, kind: SeatInfo['kind'], name?: string): SeatInfo => ({
	seat: n,
	kind,
	name,
	ready: true,
	connected: true
});

describe('names', () => {
	it('takes initials from the first and last word', () => {
		expect(initials('Mira Okafor')).toBe('MO');
		expect(initials('  ana  maria  lima ')).toBe('AL');
		expect(initials('Theo')).toBe('T');
		expect(initials('')).toBe('');
	});

	it('takes the first word as the first name', () => {
		expect(firstName('Theo Brandt')).toBe('Theo');
		expect(firstName('  Ana ')).toBe('Ana');
	});

	it('lists names the way a sentence does', () => {
		expect(listNames([])).toBe('');
		expect(listNames(['Theo'])).toBe('Theo');
		expect(listNames(['Theo', 'Ana'])).toBe('Theo and Ana');
		expect(listNames(['Theo', 'Ana', 'Raj'])).toBe('Theo, Ana and Raj');
	});

	it('names seats by kind when they have no name', () => {
		expect(seatName(seat(0, 'open'))).toBe('Open seat');
		expect(seatName(seat(0, 'open', 'Ana'))).toBe('Open seat');
		expect(seatName(seat(0, 'bot'))).toBe('Bot');
		expect(seatName(seat(0, 'bot', 'Pip'))).toBe('Pip');
		expect(seatName(seat(0, 'guest'))).toBe('Guest');
		expect(seatName(seat(0, 'member', 'Mira Okafor'))).toBe('Mira Okafor');
	});

	it('lists the other people at a table by first name, without bots', () => {
		const t = {
			yourSeat: 0,
			seats: [
				seat(0, 'member', 'Mira Okafor'),
				seat(1, 'member', 'Theo Brandt'),
				seat(2, 'bot', 'Pip'),
				seat(3, 'guest', 'Ana Lima'),
				seat(4, 'open')
			]
		} as TableSummary;
		expect(otherPlayers(t)).toEqual(['Theo', 'Ana']);
	});
});

describe('counts', () => {
	it('says one or many', () => {
		expect(plural(1, 'card')).toBe('1 card');
		expect(plural(0, 'card')).toBe('0 cards');
		expect(plural(2, 'box', 'boxes')).toBe('2 boxes');
	});

	it('gives a game’s player count as a range', () => {
		expect(playersLabel({ minPlayers: 2, maxPlayers: 2 })).toBe('2 players');
		expect(playersLabel({ minPlayers: 1, maxPlayers: 1 })).toBe('1 player');
		expect(playersLabel({ minPlayers: 2, maxPlayers: 6 })).toBe('2–6 players');
	});
});

describe('ago', () => {
	const now = Date.parse('2026-12-14T12:00:00Z');
	const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
	const before = (secs: number) => new Date(now - secs * 1000).toISOString();

	it('says just now within a minute', () => {
		expect(ago(before(30), now)).toBe('just now');
	});

	it('picks the largest whole unit', () => {
		expect(ago(before(5 * 60), now)).toBe(rtf.format(-5, 'minute'));
		expect(ago(before(2 * 3600), now)).toBe(rtf.format(-2, 'hour'));
		expect(ago(before(86400), now)).toBe(rtf.format(-1, 'day'));
		expect(ago(before(14 * 86400), now)).toBe(rtf.format(-2, 'week'));
		expect(ago(before(60 * 86400), now)).toBe(rtf.format(-2, 'month'));
		expect(ago(before(800 * 86400), now)).toBe(rtf.format(-2, 'year'));
	});
});

describe('table links', () => {
	it('drops the scheme for showing', () => {
		expect(bareLink('https://nightlight.games/t/rosy-wren-51')).toBe('nightlight.games/t/rosy-wren-51');
		expect(bareLink('http://localhost:5173/t/a-b')).toBe('localhost:5173/t/a-b');
	});

	it('reads a code from a slug or a whole link', () => {
		expect(parseTableCode('amber-otter-42')).toBe('amber-otter-42');
		expect(parseTableCode('  Amber-Otter-42 ')).toBe('amber-otter-42');
		expect(parseTableCode('https://nightlight.games/t/rosy-wren-51')).toBe('rosy-wren-51');
		expect(parseTableCode('nightlight.games/t/rosy-wren-51?x=1')).toBe('rosy-wren-51');
	});

	it('refuses what is not a code', () => {
		expect(parseTableCode('')).toBeNull();
		expect(parseTableCode('two words')).toBeNull();
		expect(parseTableCode('-leading')).toBeNull();
		expect(parseTableCode('trailing-')).toBeNull();
	});
});

describe('friendStatus', () => {
	const seen = new Date(Date.now() - 3 * 3600 * 1000).toISOString();

	it('says when an offline friend was last seen', () => {
		expect(friendStatus({ online: false, lastSeenAt: seen })).toMatch(/^Last seen /);
	});

	it('says Offline for a friend never seen', () => {
		expect(friendStatus({ online: false, lastSeenAt: '0001-01-01T00:00:00Z' })).toBe('Offline');
	});

	it('says what an online friend is playing', () => {
		const playing = { gameName: 'Chess' };
		expect(friendStatus({ online: true, lastSeenAt: seen })).toBe('Online');
		expect(friendStatus({ online: true, playing, lastSeenAt: seen })).toBe('Online · in Chess');
		expect(friendStatus({ online: true, playing, lastSeenAt: seen }, true)).toBe(
			'Online · in a Chess game'
		);
		expect(
			friendStatus({ online: true, playing: { ...playing, table: 'a-b' }, lastSeenAt: seen }, true)
		).toBe('Online · playing Chess with you');
	});
});

describe('clocks and setups', () => {
	it('labels a time control', () => {
		expect(clockLabel(null)).toBe('No clock');
		expect(clockLabel(undefined)).toBe('No clock');
		expect(clockLabel({ initial: 300, increment: 0 })).toBe('5 min');
		expect(clockLabel({ initial: 180, increment: 2 })).toBe('3 + 2');
		expect(clockLabel({ initial: 90, increment: 0 })).toBe('1.5 min');
	});

	const chess: GameInfo = {
		id: 'chess',
		name: 'Chess',
		kind: 'board',
		minPlayers: 2,
		maxPlayers: 2,
		bots: true,
		draws: true,
		options: [
			{
				key: 'side',
				label: 'Side',
				default: 'random',
				choices: [
					{ value: 'white', label: 'White' },
					{ value: 'black', label: 'Black' },
					{ value: 'random', label: 'Random' }
				]
			}
		]
	};
	const setup: Setup = {
		players: 2,
		fillWithBots: true,
		pace: 'live',
		clock: { initial: 300, increment: 3 },
		options: { side: 'white' }
	};

	it('lists a table’s settings, leaving out a fixed player count', () => {
		expect(setupRows(chess, setup)).toEqual([
			['Side', 'White'],
			['Clock', '5 + 3'],
			['Pace', 'Live'],
			['Empty seats', 'Fill with bots']
		]);
	});

	it('uses option defaults and says the pace', () => {
		const rows = setupRows(
			{ ...chess, minPlayers: 2, maxPlayers: 4, bots: false },
			{ ...setup, players: 3, pace: 'slow', clock: null, options: {} }
		);
		expect(rows).toEqual([
			['Players', '3 players'],
			['Side', 'Random'],
			['Pace', 'Slow, 3 days a move']
		]);
	});
});

describe('resultText', () => {
	const seats = [seat(0, 'member', 'Mira'), seat(1, 'member', 'Theo'), seat(2, 'bot', 'Pip')];

	it('tells you when you won, lost, tied or drew', () => {
		expect(resultText({ winners: [0], reason: 'finished' }, seats, 0)).toEqual({
			title: 'You won',
			detail: ''
		});
		expect(resultText({ winners: [1], reason: 'resigned' }, seats, 0)).toEqual({
			title: 'Theo won',
			detail: 'by resignation'
		});
		expect(resultText({ winners: [0, 2], reason: 'finished' }, seats, 0).title).toBe(
			'You tied with Pip'
		);
		expect(resultText({ winners: [1, 2], reason: 'timeout' }, seats, 0)).toEqual({
			title: 'Theo and Pip won',
			detail: 'on time'
		});
		expect(resultText({ winners: [], reason: 'draw' }, seats, 0)).toEqual({
			title: 'Draw',
			detail: 'by agreement'
		});
		expect(resultText({ winners: [0, 2], reason: 'left' }, seats, 0)).toEqual({
			title: 'You tied with Pip',
			detail: 'after a player left'
		});
	});
});

describe('outOfGame', () => {
	it('tells a player who left apart from one who resigned', () => {
		expect(outOfGame({ ...seat(0, 'member', 'Ann'), out: true })).toEqual({
			title: 'You left the game',
			detail: 'The game goes on without you.'
		});
		expect(outOfGame({ ...seat(0, 'member', 'Ann'), out: true, resigned: true })).toEqual({
			title: 'You resigned',
			detail: 'The game goes on without you.'
		});
		expect(outOfGame({ ...seat(0, 'member', 'Ann'), botPlaying: true })).toEqual({
			title: 'You resigned',
			detail: 'A bot plays the rest of the game in your seat.'
		});
		expect(outOfGame(seat(0, 'member', 'Ann'))).toBeNull();
		expect(outOfGame(undefined)).toBeNull();
	});
});

describe('resignOutcome', () => {
	const playsOn =
		'You’re out of the game for good, and nobody plays your seat. The others play on, or the game ends with whoever is ahead winning.';

	it('says the others play on when two or more people are left', () => {
		const seats = [seat(0, 'member', 'Ann'), seat(1, 'guest', 'Bob Ray'), seat(2, 'member', 'Cat')];
		expect(resignOutcome(seats, 0)).toBe(playsOn);
	});

	it('names the one person left as the winner', () => {
		const seats = [seat(0, 'member', 'Ann'), seat(1, 'guest', 'Bob Ray')];
		expect(resignOutcome(seats, 0)).toBe('The game ends, and Bob wins.');
	});

	it('names a guest with no name as Guest', () => {
		expect(resignOutcome([seat(0, 'member', 'Ann'), seat(1, 'guest')], 0)).toBe(
			'The game ends, and Guest wins.'
		);
	});

	it('does not count bots or open seats as people', () => {
		const seats = [seat(0, 'member', 'Ann'), seat(1, 'bot', 'Pip'), seat(2, 'member', 'Cat'), seat(3, 'open')];
		expect(resignOutcome(seats, 0)).toBe('The game ends, and Cat wins.');
	});

	it('does not count players already out of the game', () => {
		const seats = [
			seat(0, 'member', 'Ann'),
			{ ...seat(1, 'guest', 'Bob'), out: true },
			{ ...seat(2, 'member', 'Cat'), out: true, resigned: true },
			seat(3, 'member', 'Dan')
		];
		expect(resignOutcome(seats, 0)).toBe('The game ends, and Dan wins.');
	});

	it('does not count a seat a bot plays for someone who resigned', () => {
		const seats = [seat(0, 'member', 'Ann'), { ...seat(1, 'guest', 'Bob'), botPlaying: true }, seat(2, 'member', 'Cat')];
		expect(resignOutcome(seats, 0)).toBe('The game ends, and Cat wins.');
	});

	it('counts the people left from whichever seat is resigning', () => {
		const seats = [seat(0, 'member', 'Ann'), seat(1, 'guest', 'Bob'), seat(2, 'member', 'Cat')];
		expect(resignOutcome(seats, 2)).toBe(playsOn);
		expect(resignOutcome(seats.slice(1), 2)).toBe('The game ends, and Bob wins.');
	});

	it('says your team loses in a team game, even with your partner still playing', () => {
		const seats = [seat(0, 'member', 'Ann'), seat(1, 'guest', 'Bob'), seat(2, 'member', 'Cat'), seat(3, 'bot', 'Pip')];
		expect(resignOutcome(seats, 0, true)).toBe('The game ends, and your team loses.');
	});

	it('says you lose when nobody else is a person', () => {
		expect(resignOutcome([seat(0, 'member', 'Ann'), seat(1, 'bot', 'Pip')], 0)).toBe('The game ends, and you lose.');
		expect(resignOutcome([seat(0, 'member', 'Ann')], 0)).toBe('The game ends, and you lose.');
	});
});
