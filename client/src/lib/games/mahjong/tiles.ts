// Mahjong tile codes, as the server sends them: m1–m9 characters, p1–p9
// dots, s1–s9 bamboo, wE wS wW wN the winds and dW dG dR the dragons.

const suitNames: Record<string, string> = { m: 'characters', p: 'dots', s: 'bamboo' };
const honourNames: Record<string, string> = {
	wE: 'East wind',
	wS: 'South wind',
	wW: 'West wind',
	wN: 'North wind',
	dW: 'White dragon',
	dG: 'Green dragon',
	dR: 'Red dragon'
};

/** A tile's name: "5 of dots", "East wind". */
export function tileName(code: string): string {
	return honourNames[code] ?? `${code[1]} of ${suitNames[code[0]] ?? '?'}`;
}

/** The order tiles sort in: characters, dots, bamboo, winds, dragons. */
export const tileOrder = [
	...['m', 'p', 's'].flatMap((s) => [1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => `${s}${n}`)),
	'wE',
	'wS',
	'wW',
	'wN',
	'dW',
	'dG',
	'dR'
];

/** The bonus tile (dora) that an indicator shows: the next in its suit, winds or dragons. */
export function doraAfter(code: string): string {
	if (code[0] === 'w') {
		const winds = ['wE', 'wS', 'wW', 'wN'];
		return winds[(winds.indexOf(code) + 1) % 4];
	}
	if (code[0] === 'd') {
		const dragons = ['dW', 'dG', 'dR'];
		return dragons[(dragons.indexOf(code) + 1) % 3];
	}
	const n = Number(code[1]);
	return `${code[0]}${n === 9 ? 1 : n + 1}`;
}

/** A wind tile's name without "wind": "East". */
export function windName(code: string): string {
	return honourNames[code]?.replace(' wind', '') ?? '';
}
