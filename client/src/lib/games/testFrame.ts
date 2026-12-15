// For component tests: what the table gives a board. The status shows only
// the board's hint, the other shared side panel pieces are empty, and there
// are no clocks.

import { createRawSnippet } from 'svelte';
import type { SeatInfo } from '../api.ts';
import type { GameState } from '../live.svelte.ts';
import type { Frame } from './types.ts';

const empty = () => createRawSnippet(() => ({ render: () => '<div></div>' }));

export const frame: Frame = {
	status: createRawSnippet<[hint?: string, title?: string]>((hint) => ({
		render: () => `<p data-testid="hint">${hint?.() ?? ''}</p>`
	})),
	actions: empty(),
	info: empty(),
	clocks: []
};

/** A game in play with the given view, legal moves and players to move. */
export function state<View>(view: View, legal: string[], toMove = [0]): GameState<View> {
	return { v: 1, phase: 'playing', seat: toMove[0] ?? 0, seats: [], view, toMove, legal };
}

/** Members in seat order, by first and last name. */
export function seats(...names: string[]): SeatInfo[] {
	return names.map((name, seat) => ({
		seat,
		kind: 'member',
		name,
		handle: name.split(' ')[0].toLowerCase(),
		colour: '#7a6a58',
		ready: true,
		connected: true
	}));
}
