// What the Solitaire (Klondike) board needs to know about a deal: the
// view the server sends, where a move comes from, and which move the Hint
// button suggests.

export interface SolitaireView {
	draw: number;
	stock: number;
	/** The top three at most, the top last. */
	waste: string[];
	wasteCount: number;
	/** By suit: clubs, diamonds, spades, hearts. */
	foundations: (string[] | null)[];
	columns: { hidden: number; shown: string[] | null }[];
	moves: number;
	score: number;
	passes: number;
	won: boolean;
}

/** The foundations' suits, in the order the server keeps them. */
export const foundationSuits = ['C', 'D', 'S', 'H'];

const ranks = 'A23456789TJQK';

/**
 * Where a card move comes from, as a key the layout uses: "w" for the
 * waste, "fS" for a foundation, "tN.K" for column N from its Kth face-up
 * card. A move from the top of a column is written "tN".
 */
export function moveSource(view: SolitaireView, m: string): string {
	const from = m.split('-')[0];
	if (/^t\d$/.test(from)) {
		const col = view.columns[Number(from.slice(1))];
		return `${from}.${(col.shown?.length ?? 1) - 1}`;
	}
	return from;
}

/** Whether a card could go up on its foundation as things stand. */
function goesHome(view: SolitaireView, card: string): boolean {
	const f = view.foundations[foundationSuits.indexOf(card[1])] ?? [];
	return ranks.indexOf(card[0]) === f.length;
}

/**
 * Whether emptying a column would help: no column is empty yet, and a
 * king is waiting for the space, in the waste or with cards under it.
 */
function kingWaiting(view: SolitaireView): boolean {
	if (view.columns.some((c) => c.hidden === 0 && !c.shown?.length)) return false;
	return (
		view.waste[view.waste.length - 1]?.[0] === 'K' ||
		view.columns.some((c) => (c.shown ?? []).some((card, k) => card[0] === 'K' && (k > 0 || c.hidden > 0)))
	);
}

/** How much a card move gets done; 0 if it gets nowhere. */
function worth(view: SolitaireView, m: string): number {
	const [from, to] = m.split('-');
	if (to === 'f') return 50;
	if (from === 'w') return 30;
	if (!from.startsWith('t')) return 0; // back off a foundation
	const [col, k] = moveSource(view, m).slice(1).split('.').map(Number);
	const { hidden, shown } = view.columns[col];
	// Uncovering a face-down card is worth most.
	if (k === 0 && hidden > 0) return 40;
	// Moving part of a run helps only if the card it leaves on top can go home.
	if (k > 0) return shown && goesHome(view, shown[k - 1]) ? 20 : 0;
	// Moving a whole column helps only if a king is waiting for the space.
	return shown?.[0]?.[0] !== 'K' && kingWaiting(view) ? 5 : 0;
}

/**
 * The move the Hint button suggests among the legal ones, or null if none
 * helps. Only moves that get somewhere count: shuffling a card between two
 * piles that both take it, or taking one back off a foundation, would have
 * the hint send the player back and forth, so when no card move helps it
 * points at the stock instead.
 */
export function hintMove(view: SolitaireView, legal: string[]): string | null {
	let best: string | null = null;
	let bestWorth = 0;
	for (const m of legal) {
		if (!m.includes('-')) continue;
		const w = worth(view, m);
		if (w > bestWorth) [best, bestWorth] = [m, w];
	}
	return best ?? (legal.includes('draw') ? 'draw' : null);
}
