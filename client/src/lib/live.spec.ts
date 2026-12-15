import { describe, expect, it } from 'vitest';
import { clockLeft, formatClock } from './live.svelte.ts';

describe('clockLeft', () => {
	const clock = { left: [60_000, 30_000], running: [0], at: 1_000 };

	it('counts down only the running clocks', () => {
		expect(clockLeft(clock, 0, 6_000)).toBe(55_000);
		expect(clockLeft(clock, 1, 6_000)).toBe(30_000);
	});

	it('stops at zero', () => {
		expect(clockLeft(clock, 0, 100_000)).toBe(0);
	});

	it('gives zero for a seat it doesn’t know', () => {
		expect(clockLeft(clock, 5, 6_000)).toBe(0);
	});
});

describe('formatClock', () => {
	it('shows minutes and seconds, rounding up', () => {
		expect(formatClock(245_000)).toBe('4:05');
		expect(formatClock(244_100)).toBe('4:05');
		expect(formatClock(60_000)).toBe('1:00');
		expect(formatClock(10_000)).toBe('0:10');
	});

	it('shows tenths in the last ten seconds', () => {
		expect(formatClock(9_340)).toBe('0:09.3');
		expect(formatClock(0)).toBe('0:00.0');
	});

	it('shows hours for long clocks', () => {
		expect(formatClock(3 * 3600_000)).toBe('3:00:00');
		expect(formatClock(3600_000 + 65_000)).toBe('1:01:05');
	});
});
