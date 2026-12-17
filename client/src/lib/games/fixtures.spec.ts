// The client's own copies of what the server's boards mean, checked
// against what the server works out (see fixtures.ts).
import { describe, expect, it } from 'vitest';
import { board as landlordBoard } from './landlord.ts';
import { fixtures } from './fixtures.ts';
import { doraAfter, tileName, tileOrder } from './mahjong/tiles.ts';
import { drawnIndex, homeColumns, isSafe, lastTrack, square, track, trackLength } from './ludo.ts';

describe('Ludo against the server', () => {
	const games = fixtures<
		{ quarters: number[]; tokens: number[][] },
		{ track: number; lastTrack: number; home: number; safe: number[] },
		{ squares: number[][] }
	>('ludo');
	const facts = games[0].facts!;

	it('has the same track, safe squares and home column', () => {
		expect(trackLength).toBe(facts.track);
		expect(track).toHaveLength(facts.track);
		expect(lastTrack).toBe(facts.lastTrack);
		expect([...Array(trackLength).keys()].filter(isSafe)).toEqual(facts.safe);
		for (const column of homeColumns) expect(column).toHaveLength(facts.home - facts.lastTrack - 1);
	});

	it('puts every token on the square the server has it on, from yard to home', () => {
		let checked = 0;
		for (const g of games) {
			for (const s of g.states) {
				s.view.tokens.forEach((ts, seat) =>
					ts.forEach((pos, t) => {
						const sq = square(s.view.quarters[seat], pos);
						expect(sq, `seat ${seat}'s token ${t} at ${pos}, move ${s.ply}`).toBe(s.facts!.squares[seat][t]);
						if (sq >= 0) checked++;
					})
				);
			}
		}
		expect(checked).toBeGreaterThan(100);
	});

	it('draws a track square in the same place for every player, turned round with the board', () => {
		// The square drawn at the bottom-left start is the viewer's own start.
		for (const mine of [0, 1, 2, 3]) {
			expect(drawnIndex(13 * mine, mine)).toBe(0);
			const drawn = [...Array(trackLength).keys()].map((sq) => drawnIndex(sq, mine));
			expect(new Set(drawn).size).toBe(trackLength);
		}
	});
});

describe('Landlord against the server', () => {
	const facts = fixtures<unknown, { board: typeof landlordBoard }>('landlord')[0].facts!;

	it('has the same forty squares, prices, rents and taxes', () => {
		expect(landlordBoard).toHaveLength(facts.board.length);
		landlordBoard.forEach((sq, i) => {
			const server = facts.board[i];
			// The client lists rents only for streets; the server keeps six for every square.
			const rent = sq.kind === 'street' ? server.rent : server.rent.filter((r) => r > 0);
			expect({ ...sq }, `square ${i}`).toEqual({ ...server, rent });
		});
	});
});

describe('Mahjong against the server', () => {
	interface View {
		players: { melds: { kind: string; tiles: string[]; from: number }[]; discards: { tile: string; called?: boolean }[] }[];
	}
	const games = fixtures<View, { tiles: string[]; dora: Record<string, string> }>('mahjong');
	const facts = games[0].facts!;

	it('knows every tile the server has, in the same order, and names each', () => {
		expect(tileOrder).toEqual(facts.tiles);
		for (const code of facts.tiles) expect(tileName(code), code).not.toContain('?');
	});

	it('finds the same dora for every indicator', () => {
		for (const code of facts.tiles) expect(doraAfter(code), code).toBe(facts.dora[code]);
	});

	it('reads the called tile first in each called set', () => {
		// A called tile stays in its discarder's pond, marked called. The
		// board turns a set's first tile sideways as the called one.
		let sets = 0;
		for (const s of games[0].states) {
			const firsts = s.view.players.map(() => [] as string[]);
			for (const p of s.view.players)
				for (const m of p.melds)
					if (m.kind !== 'ankan') {
						firsts[m.from].push(m.tiles[0]);
						sets++;
					}
			s.view.players.forEach((p, seat) => {
				const called = p.discards.filter((d) => d.called).map((d) => d.tile);
				expect(called.sort(), `seat ${seat}'s called discards, move ${s.ply}`).toEqual(firsts[seat].sort());
			});
		}
		expect(sets).toBeGreaterThan(20);
	});
});
