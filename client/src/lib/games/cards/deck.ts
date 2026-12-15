// The classic deck of the Round 3 designs: how a card code such as "QS"
// or "TH" reads, and where the pips sit on each face. Faces are drawn on
// an 80 × 112 canvas; the symbols they use are in deck-defs.svg.

export interface Suit {
	/** The symbol id in deck-defs.svg. */
	symbol: string;
	name: string;
	red: boolean;
}

export const suits: Record<string, Suit> = {
	C: { symbol: 's-club', name: 'clubs', red: false },
	D: { symbol: 's-diamond', name: 'diamonds', red: true },
	S: { symbol: 's-spade', name: 'spades', red: false },
	H: { symbol: 's-heart', name: 'hearts', red: true }
};

/** The suits in the order a suit picker lists them. */
export const suitOrder = ['C', 'D', 'H', 'S'];

/** Ink and red, as printed. */
export const ink = '#141414';
export const red = '#d0202b';

const rankText: Record<string, string> = { T: '10', J: 'J', Q: 'Q', K: 'K', A: 'A' };
const rankNames: Record<string, string> = {
	T: '10',
	J: 'jack',
	Q: 'queen',
	K: 'king',
	A: 'ace'
};

/** The index printed in a card's corner: "10", "Q". */
export function rankLabel(card: string): string {
	return rankText[card[0]] ?? card[0];
}

/** "queen of spades", "10 of hearts". */
export function cardName(card: string): string {
	const suit = suits[card[1]];
	if (!suit) return 'card';
	return `${rankNames[card[0]] ?? card[0]} of ${suit.name}`;
}

/** "a seven", "an eight": a rank as a sentence names it. */
export function rankWord(rank: string): string {
	const words: Record<string, string> = {
		'2': 'two',
		'3': 'three',
		'4': 'four',
		'5': 'five',
		'6': 'six',
		'7': 'seven',
		'8': 'eight',
		'9': 'nine',
		T: 'ten',
		J: 'jack',
		Q: 'queen',
		K: 'king',
		A: 'ace'
	};
	const w = words[rank] ?? rank;
	return /^[ae]/.test(w) ? `an ${w}` : `a ${w}`;
}

/** A pip: its top-left corner, and whether it is printed upside down. */
export type Pip = [x: number, y: number, flipped?: boolean];

// The columns and rows of the number cards.
const L = 18;
const M = 32.5;
const R = 47;
const top: Pip[] = [
	[L, 17.5],
	[R, 17.5]
];
const bottom: Pip[] = [
	[L, 79.5, true],
	[R, 79.5, true]
];

export const pips: Record<string, Pip[]> = {
	'2': [
		[M, 17.5],
		[M, 79.5, true]
	],
	'3': [
		[M, 17.5],
		[M, 48.5],
		[M, 79.5, true]
	],
	'4': [...top, ...bottom],
	'5': [...top, [M, 48.5], ...bottom],
	'6': [...top, [L, 48.5], [R, 48.5], ...bottom],
	'7': [...top, [M, 33], [L, 48.5], [R, 48.5], ...bottom],
	'8': [...top, [M, 33], [L, 48.5], [R, 48.5], [M, 64, true], ...bottom],
	'9': [...top, [L, 38.2], [R, 38.2], [M, 48.5], [L, 58.8, true], [R, 58.8, true], ...bottom],
	T: [
		...top,
		[M, 27.8],
		[L, 38.2],
		[R, 38.2],
		[L, 58.8, true],
		[R, 58.8, true],
		[M, 69.2, true],
		...bottom
	]
};

/** Number cards print this size of pip. */
export const pipSize = 15;
