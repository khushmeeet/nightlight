// Each board drawn at positions from real games (see fixtures.ts), as
// each seat sees them, and read back from the screen: what every square
// says it holds, and where it is, against the server's own view of the
// game. A board that draws a piece on the wrong square, or can't draw a
// late position at all, fails here.
import '../../app.css';
import { tick, type Component } from 'svelte';
import { describe, expect, it } from 'vitest';
import Backgammon from './Backgammon.svelte';
import Checkers from './Checkers.svelte';
import Dominoes from './Dominoes.svelte';
import Chess from './Chess.svelte';
import FourInARow from './FourInARow.svelte';
import Go from './Go.svelte';
import Landlord from './Landlord.svelte';
import Ludo from './Ludo.svelte';
import Mahjong from './Mahjong.svelte';
import { fixtures, where, type Fixture, type FixtureState } from './fixtures.ts';
import { frame, renderBoard, seats, state } from './testFrame.ts';
import { who, type BoardProps } from './types.ts';

const names = ['Mira Okafor', 'Ana Lima', 'Raj Kumar', 'Theo Brandt'];

// Each board's own view type; the views saved are the server's, read here
// only for what each test checks.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
type AnyBoard = Component<BoardProps<any>>;

/** Draws a saved position for its seat, able to move when it's their turn. */
function draw<View>(
	board: AnyBoard,
	f: Fixture<View>,
	s: FixtureState<View>,
	onmove: (move: string) => void = () => {}
) {
	const canMove = s.toMove.includes(s.seat) && s.legal.length > 0;
	const table = state(s.view, canMove ? s.legal : [], s.toMove);
	return renderBoard(board as Component<BoardProps<View>>, {
		table,
		seats: seats(...names.slice(0, f.players)),
		me: s.seat,
		canMove,
		onmove,
		frame
	});
}

/** Every saved position of a game, for it.each. */
function positions<View>(game: string) {
	return fixtures<View>(game).flatMap((f) => f.states.map((s) => [where(f, s), f, s] as const));
}

/** A button's label. */
const label = (b: Element) => b.getAttribute('aria-label') ?? '';

/**
 * Where buttons laid out on a grid sit, as row and column counted from the
 * top left, from their centres on the screen.
 */
function gridOf(buttons: Element[], rows: number, cols: number): Map<Element, [number, number]> {
	const centres = buttons.map((b) => {
		const r = b.getBoundingClientRect();
		return [r.left + r.width / 2, r.top + r.height / 2];
	});
	const xs = centres.map((c) => c[0]);
	const ys = centres.map((c) => c[1]);
	const [x0, y0] = [Math.min(...xs), Math.min(...ys)];
	const dx = (Math.max(...xs) - x0) / (cols - 1);
	const dy = (Math.max(...ys) - y0) / (rows - 1);
	return new Map(
		buttons.map((b, i) => [b, [Math.round((centres[i][1] - y0) / dy), Math.round((centres[i][0] - x0) / dx)]])
	);
}

describe('Chess at saved positions', () => {
	interface View {
		fen: string;
		white: number;
	}
	const pieceNames: Record<string, string> = { p: 'pawn', n: 'knight', b: 'bishop', r: 'rook', q: 'queen', k: 'king' };

	it.each(positions<View>('chess'))('%s', async (_, f, s) => {
		const { container } = await draw(Chess, f, s);
		const board = container.querySelector('[role="group"][aria-label^="Board"]')!;
		const buttons = [...board.querySelectorAll('button')];
		expect(buttons).toHaveLength(64);
		const grid = gridOf(buttons, 8, 8);
		// The FEN's ranks run from 8 down to 1, files from a.
		const ranks = s.view.fen.split(' ')[0].split('/');
		const whiteBottom = s.seat === s.view.white;
		for (const b of buttons) {
			const sq = label(b).split(',')[0];
			const file = sq.charCodeAt(0) - 97;
			const rank = Number(sq[1]) - 1;
			const row = [...ranks[7 - rank].replace(/\d/g, (n) => '.'.repeat(Number(n)))];
			const p = row[file];
			const want = p === '.' ? sq : `${sq}, ${p === p.toUpperCase() ? 'white' : 'black'} ${pieceNames[p.toLowerCase()]}`;
			expect(label(b), `${sq}`).toBe(want);
			// White's first rank is nearest White, and a1 on their left.
			expect(grid.get(b), `${sq} on the screen`).toEqual(whiteBottom ? [7 - rank, file] : [rank, 7 - file]);
		}
	});
});

describe('Checkers at saved positions', () => {
	interface View {
		board: string;
	}
	const pieces: Record<string, string> = { b: 'black piece', B: 'black king', w: 'red piece', W: 'red king', '.': 'empty' };

	it.each(positions<View>('checkers'))('%s', async (_, f, s) => {
		const { container } = await draw(Checkers, f, s);
		const buttons = [...container.querySelectorAll('[data-board] button')].filter((b) => label(b).startsWith('Square '));
		expect(buttons).toHaveLength(32);
		const grid = gridOf(buttons, 8, 8);
		for (const b of buttons) {
			const n = Number(label(b).split(/[ ,]/)[1]);
			// The server's numbering: row 0 is the dark side's back row, and
			// on even rows the dark squares are the odd columns. Each player
			// sees their own back row nearest them, the board turned round.
			const row = Math.floor((n - 1) / 4);
			const col = 2 * ((n - 1) % 4) + (row % 2 === 0 ? 1 : 0);
			// Named with the dark side's back row as rank 8.
			const name = 'abcdefgh'[col] + (8 - row);
			expect(label(b), `square ${n}`).toBe(
				`Square ${n}, ${name}, ${pieces[s.view.board[n - 1]]}${label(b).endsWith(', move here') ? ', move here' : ''}`
			);
			expect(grid.get(b), `square ${n} on the screen`).toEqual(s.seat === 0 ? [7 - row, 7 - col] : [row, col]);
		}
	});
});

describe('Go at saved positions', () => {
	interface View {
		size: number;
		board: string;
	}
	const stones: Record<string, string> = { x: 'black stone', o: 'white stone', '.': 'empty' };

	it.each(positions<View>('go'))('%s', async (_, f, s) => {
		const { container } = await draw(Go, f, s);
		const n = s.view.size;
		// The points, row by row from the top: a button where you can play.
		const cells = [...container.querySelector('[style*="grid-template-rows"]')!.children];
		expect(cells).toHaveLength(n * n);
		const grid = gridOf(cells, n, n);
		const cellAt = (x: number, y: number) =>
			cells.findIndex((c) => {
				const r = c.getBoundingClientRect();
				return x >= r.left && x < r.right && y >= r.top && y < r.bottom;
			});
		cells.forEach((cell, p) => {
			const [row, col] = [Math.floor(p / n), p % n];
			expect(grid.get(cell), `point ${p} on the screen`).toEqual([row, col]);
			if (cell.tagName !== 'BUTTON') return;
			// Columns are lettered without I; rows counted up from the bottom.
			const name = 'ABCDEFGHJKLMNOPQRST'[col] + (n - row);
			expect(label(cell), name).toMatch(new RegExp(`^${name}, ${stones[s.view.board[p]]}`));
			if (s.legal.includes(name) && s.toMove.includes(s.seat)) expect(label(cell), name).toContain('play here');
		});
		// Every point the server offers can be pressed.
		const offered = s.toMove.includes(s.seat) ? s.legal.filter((m) => /^[A-T]\d+$/.test(m)) : [];
		const playable = cells.filter((c) => label(c).includes('play here')).map((c) => label(c).split(',')[0]);
		expect(playable.sort()).toEqual(offered.sort());
		// Each stone drawn sits on the point the server has it on.
		const drawn = [...container.querySelectorAll('circle[fill^="url(#go"]')];
		expect(drawn).toHaveLength([...s.view.board].filter((ch) => ch !== '.').length);
		for (const c of drawn) {
			const r = c.getBoundingClientRect();
			const p = cellAt(r.left + r.width / 2, r.top + r.height / 2);
			expect(s.view.board[p], `stone at point ${p}`).toBe(c.getAttribute('fill') === 'url(#goB)' ? 'x' : 'o');
		}
	});
});

describe('Backgammon at saved positions', () => {
	interface View {
		points: number[];
		bar: number[];
		off: number[];
	}

	it.each(positions<View>('backgammon'))('%s', async (_, f, s) => {
		const { container } = await draw(Backgammon, f, s);
		const { points, bar, off } = s.view;
		// Positive counts are yours: fifteen each, with the bar and the tray.
		const mine = points.filter((n) => n > 0).reduce((a, n) => a + n, 0);
		const theirs = points.filter((n) => n < 0).reduce((a, n) => a - n, 0);
		expect(mine + bar[s.seat] + off[s.seat]).toBe(15);
		expect(theirs + bar[1 - s.seat] + off[1 - s.seat]).toBe(15);

		const at = new Map<number, DOMRect>();
		for (const b of container.querySelectorAll('button')) {
			const m = /^Point (\d+), (.*?)(, move here)?$/.exec(label(b));
			if (!m) continue;
			const p = Number(m[1]);
			const n = points[p - 1];
			expect(m[2], `point ${p}`).toBe(n === 0 ? 'empty' : `${Math.abs(n)} ${n > 0 ? 'yours' : 'theirs'}`);
			at.set(p, b.getBoundingClientRect());
		}
		expect(at.size).toBe(24);
		// Your home board at the bottom right: 1 to 12 along the bottom from
		// the right, then 13 to 24 along the top from the left.
		for (let p = 1; p < 24; p++) {
			const [a, b] = [at.get(p)!, at.get(p + 1)!];
			if (p < 12) expect(b.left, `point ${p + 1} left of ${p}`).toBeLessThan(a.left);
			if (p > 12) expect(b.left, `point ${p + 1} right of ${p}`).toBeGreaterThan(a.left);
			if (p === 12) expect(b.left, 'point 13 above 12').toBeCloseTo(a.left, 0);
		}
		expect(at.get(13)!.bottom).toBeLessThanOrEqual(at.get(12)!.top + 1);
	});
});

describe('Four in a Row at saved positions', () => {
	interface View {
		cells: number[][];
	}

	it.each(positions<View>('four-in-a-row'))('%s', async (_, f, s) => {
		const { container } = await draw(FourInARow, f, s);
		const { cells } = s.view;
		const columns = [...container.querySelectorAll('button')].filter((b) => label(b).startsWith('Drop in column'));
		expect(columns).toHaveLength(cells[0].length);
		const colourOf = new Map<number, string>();
		columns.forEach((button, c) => {
			expect(label(button)).toBe(`Drop in column ${c + 1}`);
			// Only the columns the server offers can be pressed.
			expect(button.disabled, `column ${c + 1}`).toBe(!s.legal.includes(String(c)));
			const discs = [...button.children];
			expect(discs).toHaveLength(cells.length);
			discs.forEach((disc, r) => {
				// Row 0 at the bottom.
				if (r > 0) expect(disc.getBoundingClientRect().top).toBeLessThan(discs[r - 1].getBoundingClientRect().top);
				// Discs are drawn with a gradient, empty holes without.
				const colour = getComputedStyle(disc).backgroundImage;
				const v = cells[r][c];
				if (v === 0) expect(colour, `row ${r + 1}, column ${c + 1}`).toBe('none');
				else {
					expect(colour, `row ${r + 1}, column ${c + 1}`).not.toBe('none');
					expect(colourOf.get(v) ?? colour, `seat ${v - 1}'s discs`).toBe(colour);
					colourOf.set(v, colour);
				}
			});
		});
		if (colourOf.size === 2) expect(colourOf.get(1)).not.toBe(colourOf.get(2));
	});
});

describe('Landlord at saved positions', () => {
	interface View {
		owner: number[];
	}
	const board = fixtures<View, { board: { name: string }[] }>('landlord')[0].facts!.board;

	it.each(positions<View>('landlord'))('%s', async (_, f, s) => {
		const { container } = await draw(Landlord, f, s);
		const drawn = container.querySelector('svg[aria-label="Landlord board"]')!.parentElement!;
		const squares = [...drawn.querySelectorAll(':scope > button')];
		expect(squares).toHaveLength(40);
		const centres = squares.map((b) => {
			const r = b.getBoundingClientRect();
			return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
		});
		squares.forEach((b, i) => {
			const o = s.view.owner[i];
			expect(label(b), `square ${i}`).toMatch(new RegExp(`^${board[i].name}(,|$)`));
			if (o === s.seat) expect(label(b), `square ${i}`).toContain(', yours');
			else if (o >= 0) expect(label(b), `square ${i}`).toContain(`, owned by ${names[o].split(' ')[0]}`);
			else expect(label(b), `square ${i}`).not.toMatch(/yours|owned by/);
		});
		// Round the board from Start at the bottom right: left along the
		// bottom, up the left side, right along the top, down the right.
		for (let i = 1; i < 40; i++) {
			const [a, b] = [centres[i - 1], centres[i]];
			const side = Math.floor((i - 1) / 10);
			const step = [b.x < a.x, b.y < a.y, b.x > a.x, b.y > a.y][side];
			expect(step, `square ${i} follows ${i - 1}`).toBe(true);
		}
	});
});

describe('Ludo at saved positions', () => {
	interface View {
		quarters: number[];
		tokens: number[][];
		phase: string;
	}
	// Each quarter's colour, in the order play goes round.
	const fills = ['#2456b0', '#d0202b', '#2f8a5a', '#e9b530'];
	const ids = 'brgy';
	const size = 40;
	type Cell = [number, number];
	const cellOf = (r: Element): Cell => [Number(r.getAttribute('y')) / size, Number(r.getAttribute('x')) / size];
	const key = ([row, col]: Cell) => `${row},${col}`;

	it.each(positions<View>('ludo'))('%s draws each token where the server has it', async (_, f, s) => {
		const { container } = await draw(Ludo, f, s);
		const svg = container.querySelector('svg[aria-label="Ludo board"]')!;
		// The squares, drawn round the track and then up each home column.
		const squares = [...svg.querySelectorAll(`rect[width="${size}"]`)];
		const track = squares.slice(0, 52);
		const homes = squares.slice(52);
		expect(homes).toHaveLength(20);
		const fillOf = (r: Element) => r.getAttribute('fill');
		// Tokens drawn, by colour, on the squares of the board.
		const drawn = new Map<string, string[]>();
		// One head to each pawn, drawn 24.2 above its foot, which stands 9 below the square's centre.
		for (const head of svg.querySelectorAll('circle[fill^="url(#ldH"]')) {
			const id = /ldH(\w)/.exec(head.getAttribute('fill')!)![1];
			const [x, y] = [Number(head.getAttribute('cx')), Number(head.getAttribute('cy')) + 24.2 - 9];
			drawn.set(id, [...(drawn.get(id) ?? []), key([Math.floor(y / size), Math.floor(x / size)])]);
		}
		const boardCells = new Set(squares.map((r) => key(cellOf(r))));

		s.view.tokens.forEach((tokens, seat) => {
			const q = s.view.quarters[seat];
			// A token goes from its own start, the square in its colour,
			// once round the track and up its own home column.
			const start = track.findIndex((r) => fillOf(r) === fills[q]);
			expect(start, `seat ${seat}'s start`).toBeGreaterThanOrEqual(0);
			const column = homes.filter((r) => fillOf(r) === fills[q]);
			expect(column).toHaveLength(5);
			const want = tokens
				.filter((pos) => pos >= 0 && pos <= 55)
				.map((pos) => key(cellOf(pos <= 50 ? track[(start + pos) % 52] : column[pos - 51])));
			const got = (drawn.get(ids[q]) ?? []).filter((k) => boardCells.has(k));
			expect(got.sort(), `seat ${seat}'s tokens at ${tokens.join(' ')}`).toEqual(want.sort());
			// The home column leads on from the last square of the track.
			const [a, b] = [cellOf(track[(start + 50) % 52]), cellOf(column[0])];
			expect(Math.abs(a[0] - b[0]) + Math.abs(a[1] - b[1]), `seat ${seat}'s home column`).toBe(1);
		});
		// Your own start is on the bottom-left arm.
		const [row, col] = cellOf(track.find((r) => fillOf(r) === fills[s.view.quarters[s.seat]])!);
		expect(row).toBeGreaterThan(7);
		expect(col).toBeLessThan(7);
	});

	it.each(positions<View>('ludo'))('%s glows the tokens the server lets move', async (_, f, s) => {
		const { container } = await draw(Ludo, f, s);
		// A glowing token for every move the server offers, and no others.
		const offered = s.toMove.includes(s.seat) ? s.legal.filter((m) => m.startsWith('move:')) : [];
		const buttons = [...container.querySelectorAll('button')].filter((b) => label(b).startsWith('Move your token'));
		expect(buttons.map((b) => Number(/token (\d)/.exec(label(b))![1]) - 1).sort()).toEqual(
			offered.map((m) => Number(m.slice(5))).sort()
		);
	});
});

describe('Dominoes at saved positions', () => {
	interface View {
		hand: string[] | null;
		line: string[] | null;
	}
	interface Facts {
		/** The numbers open at the start and the end of the line. */
		ends: [number, number];
		/** Which end of the line each move puts its tile on. */
		sides: Record<string, 'start' | 'end'>;
	}
	const dash = (t: string) => t.replace('-', '–');
	const press = async (b: Element) => {
		(b as HTMLElement).click();
		await tick();
	};

	it.each(positions<View>('dominoes'))('%s', async (_, f, s) => {
		const facts = s.facts as Facts | undefined;
		const { container } = await draw(Dominoes, f, s);
		// The line in the server's order, and its open ends.
		const line = container.querySelector('[role="group"][aria-label="The line"]');
		const drawn = line ? [...line.querySelectorAll('[role="img"]')].map(label).filter((l) => !l.startsWith('Open end')) : [];
		expect(drawn).toEqual((s.view.line ?? []).map(dash));
		if (facts) {
			const end = (where: string) => container.querySelector(`[aria-label^="Open end at the ${where} of the line"]`);
			expect(label(end('start')!)).toBe(`Open end at the start of the line: ${facts.ends[0]}`);
			expect(label(end('end')!)).toBe(`Open end at the end of the line: ${facts.ends[1]}`);
		}
		const hand = container.querySelector('[role="group"][aria-label="Your tiles"]');
		expect(hand ? [...hand.querySelectorAll('button')].map(label) : []).toEqual((s.view.hand ?? []).map(dash));
	});

	// Every move that plays at an end, from every saved position, played
	// by pressing the tile and, when it fits both ends, the end.
	const plays = positions<View>('dominoes').flatMap(([name, f, s]) =>
		Object.entries((s.facts as Facts | undefined)?.sides ?? {}).map(
			([move, side]) => [`${move} at the ${side}, ${name}`, f, s, move, side] as const
		)
	);
	it.each(plays)('plays %s', async (_, f, s, move, side) => {
		const facts = s.facts as Facts;
		const sent: string[] = [];
		const { container } = await draw(Dominoes, f, s, (m) => sent.push(m));
		const tile = dash(move.split(':')[0]);
		const hand = container.querySelector('[role="group"][aria-label="Your tiles"]')!;
		await press([...hand.querySelectorAll('button')].find((b) => label(b) === tile)!);
		if (sent.length === 0) {
			// It fits both ends: the board asks which.
			const value = facts.ends[side === 'start' ? 0 : 1];
			const choice = container.querySelector(`button[aria-label="Play the ${tile} at the ${side} of the line, on the ${value}"]`);
			expect(choice, `the ${side} end`).not.toBeNull();
			await press(choice!);
		}
		expect(sent).toEqual([move]);
	});
});

describe('Mahjong at saved positions', () => {
	interface Meld {
		kind: string;
		tiles: string[];
		from: number;
	}
	interface View {
		phase: string;
		hand: string[];
		drawn?: string;
		players: {
			wind: string;
			tiles: number;
			drawn?: boolean;
			melds: Meld[];
			discards: { tile: string; called?: boolean }[];
		}[];
	}
	const winds: Record<string, string> = { wE: 'East', wS: 'South', wW: 'West', wN: 'North' };
	/** The tile codes drawn in an element, in order. */
	const codes = (el: Element | null) =>
		el ? [...el.querySelectorAll('use')].map((u) => u.getAttribute('href')!.replace('#mj-', '')) : [];
	const centre = (el: Element) => {
		const r = el.getBoundingClientRect();
		return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
	};

	it.each(positions<View>('mahjong'))('%s', async (_, f, s) => {
		const { container } = await draw(Mahjong, f, s);
		const players = seats(...names);
		const name = (p: number) => who(players, p, s.seat);
		const group = (label: string) => container.querySelector(`[role="group"][aria-label="${label}"]`);
		const { view } = s;

		// Every tile drawn has a face for its code.
		for (const u of container.querySelectorAll('use[href^="#mj-"]')) {
			expect(document.querySelector(u.getAttribute('href')!), u.getAttribute('href')!).not.toBeNull();
		}
		// Your hand, with the tile you just drew last.
		if (view.phase !== 'over') expect(codes(group('Your hand'))).toEqual([...view.hand, ...(view.drawn ? [view.drawn] : [])]);

		const ponds = group('Discards');
		view.players.forEach((p, seat) => {
			// The pond: discards nobody called, in order.
			if (ponds) expect(codes(group(`${name(seat)}’s discards`)), `${name(seat)}’s discards`).toEqual(p.discards.filter((d) => !d.called).map((d) => d.tile));
			if (seat !== s.seat) {
				const n = p.tiles + (p.drawn ? 1 : 0);
				expect(container.querySelector(`[aria-label="${name(seat)} has ${n} tiles"]`), `${name(seat)}'s tiles`).not.toBeNull();
			}
			// The wind each seat sits in.
			const wind = [...container.querySelectorAll('.visually-hidden')].filter((el) => el.textContent?.includes(`(${winds[p.wind]} seat)`));
			expect(wind, `${name(seat)}'s wind`).toHaveLength(1);
			let seatEl: Element | null = wind[0];
			while (seatEl && !names.some((n) => seatEl!.textContent?.includes(n.split(' ')[0]) || seatEl!.textContent?.includes('You'))) seatEl = seatEl.parentElement;
			expect(seatEl?.textContent, `${winds[p.wind]} seat`).toContain(name(seat));

			// Called sets: the called tile turned sideways, toward the
			// player it came from: first from the left, in the middle from
			// across, last from the right. A concealed kan shows two backs.
			const sets = p.melds.length ? [...group(`${name(seat)}’s called sets`)!.children] : [];
			expect(sets).toHaveLength(p.melds.length);
			p.melds.forEach((m, i) => {
				const tiles = [...sets[i].children];
				expect(tiles, `${name(seat)}'s ${m.kind}`).toHaveLength(m.tiles.length);
				const turned = tiles.findIndex((t) => t.classList.contains('rotate-90'));
				if (m.kind === 'ankan') {
					expect(turned).toBe(-1);
					expect(codes(sets[i])).toEqual(m.tiles.slice(1, 3));
					return;
				}
				const rel = (m.from - seat + 4) % 4;
				const want = rel === 3 ? 0 : rel === 2 ? 1 : tiles.length - 1;
				expect(turned, `${name(seat)}'s ${m.kind} called from ${name(m.from)}`).toBe(want);
				expect(codes(tiles[turned])).toEqual([m.tiles[0]]);
				expect(codes(sets[i]).sort()).toEqual([...m.tiles].sort());
			});
		});

		// Play goes to the right: the next seat's pond is on your right,
		// the one after across, the last on your left.
		if (ponds) {
			const c = centre(ponds);
			const at = (seat: number) => centre(group(`${name(seat)}’s discards`)!);
			expect(at(s.seat).y).toBeGreaterThan(c.y);
			expect(at((s.seat + 1) % 4).x).toBeGreaterThan(c.x);
			expect(at((s.seat + 2) % 4).y).toBeLessThan(c.y);
			expect(at((s.seat + 3) % 4).x).toBeLessThan(c.x);
		}
	});
});
