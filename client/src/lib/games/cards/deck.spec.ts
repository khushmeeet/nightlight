import { describe, expect, it } from 'vitest';
import { cardName, pipSize, pips, rankLabel, rankWord, suitOrder, suits } from './deck.ts';

describe('the classic deck', () => {
	it('names cards as a person would', () => {
		expect(cardName('QS')).toBe('queen of spades');
		expect(cardName('TH')).toBe('10 of hearts');
		expect(cardName('AC')).toBe('ace of clubs');
		expect(cardName('7D')).toBe('7 of diamonds');
		expect(cardName('7X')).toBe('card');
	});

	it('prints 10 for a ten and the letter for the rest', () => {
		expect(rankLabel('TH')).toBe('10');
		expect(rankLabel('KD')).toBe('K');
		expect(rankLabel('2C')).toBe('2');
	});

	it('puts a or an before a rank', () => {
		expect(rankWord('7')).toBe('a seven');
		expect(rankWord('8')).toBe('an eight');
		expect(rankWord('A')).toBe('an ace');
		expect(rankWord('Q')).toBe('a queen');
	});

	it('colours hearts and diamonds red', () => {
		expect(suitOrder.filter((s) => suits[s].red)).toEqual(['D', 'H']);
	});

	it('prints as many pips as the card’s number', () => {
		for (const [rank, n] of [
			['2', 2],
			['3', 3],
			['4', 4],
			['5', 5],
			['6', 6],
			['7', 7],
			['8', 8],
			['9', 9],
			['T', 10]
		] as const) {
			expect(pips[rank]).toHaveLength(n);
		}
	});

	it('keeps every pip on the face, upside down only in the lower half', () => {
		for (const [rank, layout] of Object.entries(pips)) {
			for (const [x, y, flipped] of layout) {
				expect(x, rank).toBeGreaterThanOrEqual(0);
				expect(x + pipSize, rank).toBeLessThanOrEqual(80);
				expect(y + pipSize, rank).toBeLessThanOrEqual(112);
				// The face's middle is y = 56; a pip below it is printed turned round.
				if (flipped) expect(y + pipSize / 2, rank).toBeGreaterThan(56);
				else expect(y + pipSize / 2, rank).toBeLessThanOrEqual(56);
			}
		}
	});
});
