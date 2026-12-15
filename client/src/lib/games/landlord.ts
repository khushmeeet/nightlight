// The Landlord board as the server has it (server/internal/game/landlord/
// board.go): forty squares from Start round to Crescent Hill, with what
// each costs and earns. The client keeps its own copy to draw the board
// and the deeds.

export type Kind =
	| 'start'
	| 'street'
	| 'station'
	| 'utility'
	| 'tax'
	| 'luck'
	| 'post'
	| 'jail'
	| 'parking'
	| 'gotojail';

export interface Square {
	name: string;
	kind: Kind;
	price: number;
	/** A street's colour group, 0 to 7, or -1. */
	group: number;
	/** A street's rent with no houses up to a hotel. */
	rent: number[];
	house: number;
	tax: number;
}

const street = (
	name: string,
	price: number,
	group: number,
	house: number,
	...rent: number[]
): Square => ({
	name,
	kind: 'street',
	price,
	group,
	rent,
	house,
	tax: 0
});
const plain = (name: string, kind: Kind): Square => ({
	name,
	kind,
	price: 0,
	group: -1,
	rent: [],
	house: 0,
	tax: 0
});
const station = (name: string): Square => ({
	...plain(name, 'station'),
	price: 200
});
const utility = (name: string): Square => ({
	...plain(name, 'utility'),
	price: 150
});
const tax = (name: string, amount: number): Square => ({
	...plain(name, 'tax'),
	tax: amount
});

export const board: Square[] = [
	plain('Start', 'start'),
	street('Mill Lane', 60, 0, 50, 2, 10, 30, 90, 160, 250),
	plain('Post', 'post'),
	street('Tanner Row', 60, 0, 50, 4, 20, 60, 180, 320, 450),
	tax('Income Tax', 200),
	station('North Station'),
	street('Elm Street', 100, 1, 50, 6, 30, 90, 270, 400, 550),
	plain('Luck', 'luck'),
	street('Rowan Walk', 100, 1, 50, 6, 30, 90, 270, 400, 550),
	street('Birch Road', 120, 1, 50, 8, 40, 100, 300, 450, 600),
	plain('Jail', 'jail'),
	street('Rose Court', 140, 2, 100, 10, 50, 150, 450, 625, 750),
	utility('Gasworks'),
	street('Lilac Mews', 140, 2, 100, 10, 50, 150, 450, 625, 750),
	street('Peony Place', 160, 2, 100, 12, 60, 180, 500, 700, 900),
	station('East Station'),
	street('Copper Hill', 180, 3, 100, 14, 70, 200, 550, 750, 950),
	plain('Post', 'post'),
	street('Amber Way', 180, 3, 100, 14, 70, 200, 550, 750, 950),
	street('Saffron Rise', 200, 3, 100, 16, 80, 220, 600, 800, 1000),
	plain('Town Square', 'parking'),
	street('Market Street', 220, 4, 150, 18, 90, 250, 700, 875, 1050),
	plain('Luck', 'luck'),
	street('Crown Lane', 220, 4, 150, 18, 90, 250, 700, 875, 1050),
	street('Guild Hall', 240, 4, 150, 20, 100, 300, 750, 925, 1100),
	station('South Station'),
	street('Harbour Road', 260, 5, 150, 22, 110, 330, 800, 975, 1150),
	street('Pier Walk', 260, 5, 150, 22, 110, 330, 800, 975, 1150),
	utility('Waterworks'),
	street('Lighthouse Row', 280, 5, 150, 24, 120, 360, 850, 1025, 1200),
	plain('Go to Jail', 'gotojail'),
	street('Garden Terrace', 300, 6, 200, 26, 130, 390, 900, 1100, 1275),
	street('Orchard Close', 300, 6, 200, 26, 130, 390, 900, 1100, 1275),
	plain('Post', 'post'),
	street('Meadow Gate', 320, 6, 200, 28, 150, 450, 1000, 1200, 1400),
	station('West Station'),
	plain('Luck', 'luck'),
	street('Regent Square', 350, 7, 200, 35, 175, 500, 1100, 1300, 1500),
	tax('Luxury Tax', 100),
	street('Crescent Hill', 400, 7, 200, 50, 200, 600, 1400, 1700, 2000)
];

/** The colour of each street group, as the Round 3 design prints them. */
export const groupColours = [
	'#8a5a3c',
	'#8fcbe9',
	'#cc4f95',
	'#ef8f2f',
	'#d0202b',
	'#f3c12f',
	'#2f8a5a',
	'#1f4f9e'
];

/** Each player's token colour, by seat. */
export const tokenColours = ['#1a5ae0', '#d49a16', '#8a63d2', '#e8704f', '#2f8a5a', '#d24f8a'];

/** How many squares can be owned: streets, stations and utilities. */
export const ownableCount = board.filter((s) => s.price > 0).length;

/** The squares of a street's colour group. */
export function groupOf(sq: number): number[] {
	const g = board[sq].group;
	return g < 0 ? [] : board.flatMap((s, i) => (s.kind === 'street' && s.group === g ? [i] : []));
}

/** A deed's colour: its group's, black for a station, blue for a utility. */
export function deedColour(sq: number): string {
	const s = board[sq];
	if (s.kind === 'street') return groupColours[s.group];
	if (s.kind === 'station') return '#2b2620';
	return '#1f4f9e';
}

/** The rows a deed card lists: what it earns, and what it costs to build. */
export function deedRows(sq: number): [string, string][] {
	const s = board[sq];
	if (s.kind === 'street')
		return [
			['Rent', `$${s.rent[0]}`],
			['With 1 house', `$${s.rent[1]}`],
			['With 4 houses', `$${s.rent[4]}`],
			['With a hotel', `$${s.rent[5]}`],
			['House cost', `$${s.house}`]
		];
	if (s.kind === 'station')
		return [
			['Rent', '$25'],
			['With 2 stations', '$50'],
			['With 3 stations', '$100'],
			['With 4 stations', '$200']
		];
	if (s.kind === 'utility')
		return [
			['With one utility', '4 × the roll'],
			['With both', '10 × the roll']
		];
	return [];
}

/** "$1,240". */
export const money = (n: number) => `${n < 0 ? '−' : ''}$${Math.abs(n).toLocaleString('en-US')}`;
