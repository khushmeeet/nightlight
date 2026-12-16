// The client's own copies of what the server's boards mean, checked
// against what the server works out (see fixtures.ts).
import { describe, expect, it } from 'vitest';
import { board as landlordBoard } from './landlord.ts';
import { fixtures } from './fixtures.ts';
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
