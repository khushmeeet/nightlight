// The line of dominoes, laid out so it never scrolls: it runs left to
// right until the next tile would pass the edge of the table, turns down
// with that tile standing on end under the row's last tile, runs back
// right to left, and so on. Doubles stand across the line. Positions are
// in pixels, for tiles of 26px squares.

/** One tile placed on the table: a is its left (or top) half as drawn. */
export interface Placed {
	/** Its place in the line, from the start. */
	index: number;
	a: number;
	b: number;
	upright: boolean;
	x: number;
	y: number;
}

/** Where an open end's marker goes: a square-sized circle. */
export interface End {
	x: number;
	y: number;
	value: number;
}

export interface Snake {
	tiles: Placed[];
	/** The open ends at the start and the end of the line; null when it is empty. */
	ends: [End, End] | null;
	height: number;
}

export const square = 26;
const gap = 3;
/** Room kept at each side for an end's marker. */
const margin = square + 10;
/** A row is as tall as a double standing across it. */
const rowHeight = 2 * square;
/** From one row to the next: the row, then the tile turning under it. */
const step = 2 * (rowHeight + 4);

const parse = (t: string) => t.split('-').map(Number) as [number, number];

/** Lays out the line, given as "a-b" tiles from start to end, in a box width pixels wide. */
export function layout(line: string[], width: number): Snake {
	if (!line.length) return { tiles: [], ends: null, height: 0 };
	const lo = margin;
	const hi = Math.max(lo + 4 * square + gap, width - margin);

	const tiles: Placed[] = [];
	let row = 0;
	let dir = 1; // 1 runs right, -1 runs left
	let x = lo; // the row's leading edge
	let empty = true; // nothing in this row yet

	line.forEach((t, index) => {
		const [a, b] = parse(t);
		const upright = a === b;
		const w = upright ? square : 2 * square;
		const top = row * step;
		if (!empty && (dir === 1 ? hi - x : x - lo) < gap + w) {
			// Turn: this tile stands on end under the row's last half.
			const tx = dir === 1 ? x - square : x;
			tiles.push({ index, a, b, upright: true, x: tx, y: top + rowHeight + 4 });
			row++;
			dir = -dir;
			// The next row starts under the turn.
			x = dir === 1 ? tx : tx + square;
			empty = true;
			return;
		}
		const at = empty ? x : x + dir * gap;
		const left = dir === 1 ? at : at - w;
		// Running left, a tile is drawn turned round.
		const [da, db] = dir === 1 ? [a, b] : [b, a];
		tiles.push({ index, a: da, b: db, upright, x: left, y: top + (upright ? 0 : square / 2) });
		x = dir === 1 ? left + w : left;
		empty = false;
	});

	const startEnd: End = { x: lo - square - 6, y: square / 2, value: parse(line[0])[0] };
	const off = empty ? 0 : 6;
	const endEnd: End = {
		x: dir === 1 ? x + off : x - off - square,
		y: row * step + square / 2,
		value: parse(line[line.length - 1])[1]
	};

	// Centre what was laid out in the box.
	const spans = [
		...tiles.map((t) => [t.x, t.x + (t.upright ? square : 2 * square)]),
		[startEnd.x, startEnd.x + square],
		[endEnd.x, endEnd.x + square]
	];
	const minX = Math.min(...spans.map(([l]) => l));
	const maxX = Math.max(...spans.map(([, r]) => r));
	const shift = Math.max(0, Math.round((width - (maxX - minX)) / 2)) - minX;
	for (const t of tiles) t.x += shift;
	startEnd.x += shift;
	endEnd.x += shift;

	const height = Math.max(
		...tiles.map((t) => t.y + (t.upright ? rowHeight : square)),
		endEnd.y + square
	);
	return { tiles, ends: [startEnd, endEnd], height };
}
