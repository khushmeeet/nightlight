import { describe, expect, it } from 'vitest';
import { subtitleFor } from './subtitles.ts';

describe('subtitleFor', () => {
	it('says which side you play', () => {
		expect(subtitleFor('chess', { white: 1 }, 1)).toBe('you play White');
		expect(subtitleFor('chess', { white: 1 }, 0)).toBe('you play Black');
		expect(subtitleFor('checkers', {}, 0)).toBe('you play black');
		expect(subtitleFor('checkers', {}, 1)).toBe('you play red');
		expect(subtitleFor('go', { size: 13, blackSeat: 1 }, 1)).toBe('13 × 13 · you play Black');
		expect(subtitleFor('go', { size: 9, blackSeat: 1 }, 0)).toBe('9 × 9 · you play White');
		expect(subtitleFor('four-in-a-row', {}, 0)).toBe('you play blue');
	});

	it('counts Hearts rounds from the hands already scored', () => {
		expect(subtitleFor('hearts', { history: [], target: 100 }, 0)).toBe(
			'Round 1 · game to 100 points'
		);
		expect(subtitleFor('hearts', { history: [[], [], []], target: 50 }, 0)).toBe(
			'Round 4 · game to 50 points'
		);
	});

	it('names the new games’ settings', () => {
		expect(subtitleFor('solitaire', { draw: 3 }, 0)).toBe('Klondike · draw 3');
		expect(subtitleFor('backgammon', { match: 5, score: [2, 1] }, 0)).toBe(
			'Match to 5 · you lead 2–1'
		);
		expect(subtitleFor('backgammon', { match: 5, score: [2, 1] }, 1)).toBe(
			'Match to 5 · you trail 1–2'
		);
		expect(subtitleFor('ludo', { quarters: [0, 2] }, 1)).toBe('you are green');
		expect(subtitleFor('landlord', { lap: 6, trading: true }, 0)).toBe('Lap 6 · trading on');
		expect(subtitleFor('mahjong', { round: 'East 2' }, 0)).toBe('Riichi · East 2');
	});

	it('says nothing for other games or a missing view', () => {
		expect(subtitleFor('yacht', {}, 0)).toBe('');
		expect(subtitleFor('chess', null, 0)).toBe('');
	});
});
