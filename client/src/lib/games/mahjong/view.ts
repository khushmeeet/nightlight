// What the server sends a Mahjong player: their own hand and what everyone
// can see of the table.

export interface Meld {
	kind: 'chi' | 'pon' | 'kan' | 'ankan' | 'kakan';
	tiles: string[];
	/** The seat the tile was called from, or -1 for a concealed kan. */
	from: number;
}
export interface Discard {
	tile: string;
	riichi?: boolean;
	called?: boolean;
}
export interface Player {
	wind: string;
	points: number;
	tiles: number;
	drawn?: boolean;
	melds: Meld[];
	discards: Discard[];
	riichi?: boolean;
}
export interface Outcome {
	kind: 'ron' | 'tsumo' | 'draw';
	round: string;
	winner: number;
	from: number;
	hand?: string[];
	melds?: Meld[];
	tile?: string;
	score?: {
		yaku: { name: string; han: number }[];
		han: number;
		fu: number;
		yakuman?: number;
		base: number;
		limit?: string;
	};
	ura?: string[];
	changes: number[];
	tenpai?: boolean[];
	hands?: (string[] | null)[];
}
export interface View {
	phase: 'discard' | 'call' | 'shown' | 'over';
	length: string;
	round: string;
	roundWind: string;
	dealer: number;
	honba: number;
	sticks: number;
	wall: number;
	indicators: string[];
	turn: number;
	players: Player[];
	hand: string[];
	drawn?: string;
	waits: string[];
	furiten?: boolean;
	call?: { from: number; tile: string; chankan?: boolean };
	last?: Outcome;
	ready?: boolean[];
}
