import type { Snippet } from 'svelte';
import type { SeatInfo } from '../api.ts';
import { firstName, seatName } from '../format.ts';
import type { GameState } from '../live.svelte.ts';

/**
 * The parts of a game screen that every game shares, made by the table
 * and laid out by each board with GameLayout.
 */
export interface Frame {
	/** The top of the side panel: whose turn it is, with the board's hint. A board may name the turn itself ("You must capture"). */
	status: Snippet<[hint?: string, title?: string]>;
	/** Offer a draw and resign. */
	actions: Snippet;
	/** The table's settings, after the game's own rows. */
	info: Snippet<[rows: [string, string][]]>;
	/** Milliseconds left on each seat's clock, or null when there is no clock. */
	clocks: (number | null)[];
}

/** What every game board is given by the table. */
export interface BoardProps<View> {
	table: GameState<View>;
	seats: SeatInfo[];
	/** The viewer's seat. */
	me: number;
	/** True when the viewer may move now and nothing is in flight. */
	canMove: boolean;
	onmove: (move: string) => void;
	frame: Frame;
}

/**
 * Whether a move is one players write out rather than pick from the moves
 * the server offers: Landlord's trade offers, which name any cash and
 * properties. Every other move a board sends must be among the table's
 * legal moves.
 */
export function freeFormMove(move: string): boolean {
	return move.startsWith('offer:');
}

/** A seat's short name, as the table shows it: "You" for the viewer, else a first name. */
export function who(seats: SeatInfo[], seat: number, me: number): string {
	if (seat === me) return 'You';
	const s = seats.find((x) => x.seat === seat);
	return s ? firstName(seatName(s)) : `Seat ${seat + 1}`;
}

/** A seat's avatar colour; bots are grey. */
export function seatColour(seats: SeatInfo[], seat: number): string {
	const s = seats.find((x) => x.seat === seat);
	if (!s || s.kind === 'bot') return '#8a8276';
	return s.colour || '#7a6a58';
}
