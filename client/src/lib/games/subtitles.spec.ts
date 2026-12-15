import { describe, expect, it } from 'vitest';
import { subtitleFor } from './subtitles.ts';

describe('subtitleFor', () => {
	it('says which side you play', () => {
		expect(subtitleFor('chess', { white: 1 }, 1)).toBe('you play White');
		expect(subtitleFor('chess', { white: 1 }, 0)).toBe('you play Black');
		expect(subtitleFor('checkers', {}, 0)).toBe('you play black');
		expect(subtitleFor('checkers', {}, 1)).toBe('you play red');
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

	it('says nothing for other games or a missing view', () => {
		expect(subtitleFor('yacht', {}, 0)).toBe('');
		expect(subtitleFor('chess', null, 0)).toBe('');
	});
});
