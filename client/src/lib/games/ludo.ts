// The Ludo board's squares as cells (row, column) of its 15 × 15 grid,
// laid out as the server counts them (server/internal/game/ludo): a
// 52-square track, thirteen squares to each quarter, then each quarter's
// home column. The board is drawn with your quarter at the bottom left.

export type Cell = [row: number, column: number];

/** Turns a cell a quarter clockwise round the centre, `times` times. */
function turn([r, c]: Cell, times: number): Cell {
	for (let t = 0; t < times; t++) [r, c] = [c, 14 - r];
	return [r, c];
}

/**
 * The track, from the bottom-left start square round clockwise. Each
 * quarter's thirteen squares run up from its start, out along the arm to
 * the edge, and round the corner: the bottom-left one is drawn here and
 * turned for the others.
 */
export const track: Cell[] = [0, 1, 2, 3].flatMap((side) => {
	const part: Cell[] = [];
	for (let r = 13; r >= 9; r--) part.push([r, 6]);
	for (let c = 5; c >= 0; c--) part.push([8, c]);
	part.push([7, 0], [6, 0]);
	return part.map((cell) => turn(cell, side));
});

/** Each place's home column, from the track inwards. */
export const homeColumns: Cell[][] = [0, 1, 2, 3].map((side) =>
	[13, 12, 11, 10, 9].map((r) => turn([r, 7], side))
);

/** The track's length, and the last square a token passes before its home column. */
export const trackLength = 52;
export const lastTrack = 50;

/**
 * The track square, counted from quarter 0's start as the server counts
 * it, of a token `pos` squares on from quarter `quarter`'s start; -1 when
 * it is off the track (in the yard, up the home column or home).
 */
export const square = (quarter: number, pos: number) =>
	pos < 0 || pos > lastTrack ? -1 : (13 * quarter + pos) % trackLength;

/** Where a track square is in `track`, for the player whose quarter is drawn at the bottom left. */
export const drawnIndex = (sq: number, mine: number) => (sq - 13 * mine + 4 * trackLength) % trackLength;

/** Start squares and starred squares, where a token can't be taken. */
export const isSafe = (sq: number) => sq % 13 === 0 || sq % 13 === 8;
