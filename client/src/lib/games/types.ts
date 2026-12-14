import type { SeatInfo } from '../api.ts';
import type { GameState } from '../live.svelte.ts';

/** What every game board is given by the table. */
export interface BoardProps<View> {
	table: GameState<View>;
	seats: SeatInfo[];
	/** The viewer's seat. */
	me: number;
	/** True when the viewer may move now and nothing is in flight. */
	canMove: boolean;
	onmove: (move: string) => void;
}

/** A seat's display name: "You" for the viewer. */
export function who(seats: SeatInfo[], seat: number, me: number): string {
	if (seat === me) return 'You';
	return seats.find((s) => s.seat === seat)?.name ?? `Seat ${seat + 1}`;
}
