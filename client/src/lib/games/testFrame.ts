// For component tests: what the table gives a board. The status shows only
// the board's hint, the other shared side panel pieces are empty, and there
// are no clocks.

import { createRawSnippet, type Component } from 'svelte';
import { afterEach, expect } from 'vitest';
import { render } from 'vitest-browser-svelte';
import type { SeatInfo } from '../api.ts';
import type { GameState } from '../live.svelte.ts';
import { freeFormMove, type BoardProps, type Frame } from './types.ts';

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

// Moves boards sent that the server didn't offer, for the current test.
const unoffered: string[] = [];

afterEach(() => {
	const bad = unoffered.splice(0);
	expect(bad, 'the board sent moves the server did not offer').toEqual([]);
});

/**
 * Renders a board as render does, and fails the test if the board sends
 * a move that isn't among its table's legal moves: the server would only
 * refuse it. Moves a game lets players type out, such as Landlord's trade
 * offers, are not offered and are let through.
 */
export function renderBoard<View>(board: Component<BoardProps<View>>, props: BoardProps<View>) {
	const onmove = (move: string) => {
		if (!props.table.legal.includes(move) && !freeFormMove(move)) {
			unoffered.push(`${move} (offered: ${props.table.legal.join(' ') || 'nothing'})`);
		}
		props.onmove(move);
	};
	return render(board, { ...props, onmove });
}
