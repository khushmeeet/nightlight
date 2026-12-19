import { describe, expect, it } from 'vitest';
import { hintMove, moveSource, type SolitaireView } from './solitaire.ts';

type Column = SolitaireView['columns'][number];

/**
 * A deal for a test: the columns given (the rest face down with one card
 * showing), nothing in the stock, the waste or the foundations unless the
 * test says so.
 */
function deal(over: Partial<SolitaireView> & { cols?: Record<number, Column> } = {}): SolitaireView {
	const { cols = {}, ...rest } = over;
	const columns: Column[] = Array.from({ length: 7 }, (_, i) => cols[i] ?? { hidden: i, shown: ['2C'] });
	return {
		draw: 3,
		stock: 0,
		waste: [],
		wasteCount: 0,
		foundations: [[], [], [], []],
		columns,
		moves: 0,
		score: 0,
		passes: 0,
		won: false,
		...rest
	};
}

const diamondsTo7 = ['AD', '2D', '3D', '4D', '5D', '6D', '7D'];

describe('moveSource', () => {
	it('names a column move by the face-up card it starts from', () => {
		const v = deal({ cols: { 4: { hidden: 4, shown: ['9S', '8D', '7C'] } } });
		expect(moveSource(v, 't4-t3')).toBe('t4.2'); // the top card
		expect(moveSource(v, 't4.1-t3')).toBe('t4.1');
		expect(moveSource(v, 'w-t3')).toBe('w');
		expect(moveSource(v, 'fS-t3')).toBe('fS');
	});
});

describe('hintMove', () => {
	// The deal from the bug report: the 7 of clubs fits on either red
	// eight, so moving it across gets nowhere.
	const stuck = (foundations: SolitaireView['foundations'] = [[], [], [], []]) =>
		deal({
			waste: ['5S', 'KH', '4S'],
			wasteCount: 3,
			foundations,
			cols: {
				3: { hidden: 3, shown: ['8H'] },
				4: { hidden: 4, shown: ['9S', '8D', '7C'] }
			}
		});

	it('never moves a card between two piles that both take it', () => {
		expect(hintMove(stuck(), ['draw', 't4.2-t3', 'undo'])).toBe('draw');
		// Moved across, it is not sent back either.
		const across = deal({
			cols: {
				3: { hidden: 3, shown: ['8H', '7C'] },
				4: { hidden: 4, shown: ['9S', '8D'] }
			}
		});
		expect(hintMove(across, ['draw', 't3.1-t4'])).toBe('draw');
	});

	it('moves part of a run when the card it leaves on top can go home', () => {
		expect(hintMove(stuck([[], diamondsTo7, [], []]), ['draw', 't4.2-t3'])).toBe('t4.2-t3');
	});

	it('suggests nothing when no move helps and the stock is out', () => {
		expect(hintMove(stuck(), ['t4.2-t3', 'undo'])).toBeNull();
		expect(hintMove(deal(), [])).toBeNull();
	});

	it('turns the waste back over when the stock is empty', () => {
		expect(hintMove(deal({ waste: ['4S'], wasteCount: 5 }), ['draw'])).toBe('draw');
	});

	it('never takes a card back off a foundation', () => {
		const v = deal({ foundations: [['AC', '2C', '3C'], [], [], []], cols: { 2: { hidden: 2, shown: ['4H'] } } });
		expect(hintMove(v, ['fC-t2', 'draw'])).toBe('draw');
		expect(hintMove(v, ['fC-t2'])).toBeNull();
	});

	describe('emptying a column', () => {
		// Column 0 holds a lone queen with nothing under it: moving it onto
		// the king in column 1 empties the column.
		const queenAlone = (over: Partial<SolitaireView> & { cols?: Record<number, Column> } = {}) =>
			deal({ ...over, cols: { 0: { hidden: 0, shown: ['QH'] }, 1: { hidden: 1, shown: ['KS'] }, ...over.cols } });

		it('helps when a king in the waste is waiting for the space', () => {
			expect(hintMove(queenAlone({ waste: ['KD'], wasteCount: 1 }), ['t0-t1', 'draw'])).toBe('t0-t1');
		});

		it('helps when a king with cards under it is waiting for the space', () => {
			// The king of spades in column 1 has a face-down card under it.
			expect(hintMove(queenAlone(), ['t0-t1', 'draw'])).toBe('t0-t1');
			// So does one partway down a column.
			const v = queenAlone({ cols: { 1: { hidden: 0, shown: ['KS'] }, 5: { hidden: 0, shown: ['3H', 'KC'] } } });
			expect(hintMove(v, ['t0-t1', 'draw'])).toBe('t0-t1');
		});

		it('gets nowhere when no king is waiting', () => {
			// The only king already sits at the bottom of its own column.
			const v = queenAlone({ cols: { 1: { hidden: 0, shown: ['KS'] } } });
			expect(hintMove(v, ['t0-t1', 'draw'])).toBe('draw');
		});

		it('gets nowhere when a column is empty already', () => {
			const v = queenAlone({ waste: ['KD'], wasteCount: 1, cols: { 6: { hidden: 0, shown: [] } } });
			expect(hintMove(v, ['t0-t1', 'w-t6', 'draw'])).toBe('w-t6');
			expect(hintMove(v, ['t0-t1', 'draw'])).toBe('draw');
		});

		it('never moves a king from the bottom of one column to an empty one', () => {
			const v = deal({ waste: ['KD'], wasteCount: 1, cols: { 0: { hidden: 0, shown: ['KH', 'QS'] }, 6: { hidden: 0, shown: [] } } });
			expect(hintMove(v, ['t0.0-t6', 'draw'])).toBe('draw');
		});

		it('moves a king off face-down cards into an empty column', () => {
			const v = deal({ cols: { 2: { hidden: 2, shown: ['KH'] }, 6: { hidden: 0, shown: [] } } });
			expect(hintMove(v, ['t2-t6', 'draw'])).toBe('t2-t6');
		});
	});

	it('ranks what gets most done first', () => {
		const v = deal({
			waste: ['9H'],
			wasteCount: 1,
			foundations: [[], diamondsTo7, [], []],
			cols: {
				0: { hidden: 0, shown: ['QH'] },
				1: { hidden: 1, shown: ['KS'] },
				2: { hidden: 2, shown: ['JC'] },
				3: { hidden: 3, shown: ['8H'] },
				4: { hidden: 4, shown: ['9S', '8D', '7C'] },
				5: { hidden: 5, shown: ['AS'] },
				6: { hidden: 6, shown: ['TS'] }
			}
		});
		// Home first, then turning up a face-down card, then a card off the
		// waste, then a run that frees a card to go home, then emptying a
		// column for a king.
		const ranked = ['t5-f', 't2-t0', 'w-t6', 't4.2-t3', 't0-t1'];
		for (let i = 0; i < ranked.length; i++) {
			const legal = ['draw', ...ranked.slice(i)].reverse();
			expect(hintMove(v, legal)).toBe(ranked[i]);
		}
	});
});
