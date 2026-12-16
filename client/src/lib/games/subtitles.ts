// The game's part of a table's subtitle, after its pace and clock:
// "you play White", "Round 4 · game to 100 points".

type View = Record<string, unknown>;

const subtitles: Record<string, ((view: View, me: number) => string) | undefined> = {
	chess: (v, me) => `you play ${v.white === me ? 'White' : 'Black'}`,
	checkers: (_, me) => `you play ${me === 0 ? 'black' : 'red'}`,
	go: (v, me) =>
		`${String(v.size)} × ${String(v.size)} · you play ${v.blackSeat === me ? 'Black' : 'White'}`,
	'four-in-a-row': (_, me) => `you play ${me === 0 ? 'blue' : 'black'}`,
	hearts: (v) => {
		const round = (Array.isArray(v.history) ? v.history.length : 0) + 1;
		return `Round ${round} · game to ${String(v.target)} points`;
	},
	eights: () => 'eights are wild',
	solitaire: (v) => `Klondike · draw ${String(v.draw)}`,
	backgammon: (v, me) => {
		const score = Array.isArray(v.score) ? (v.score as number[]) : [0, 0];
		const [mine, theirs] = [score[me] ?? 0, score[1 - me] ?? 0];
		const lead =
			mine > theirs
				? `you lead ${mine}–${theirs}`
				: mine < theirs
					? `you trail ${mine}–${theirs}`
					: `level at ${mine}–${theirs}`;
		return `Match to ${String(v.match)} · ${lead}`;
	},
	ludo: (v, me) => {
		const quarters = Array.isArray(v.quarters) ? (v.quarters as number[]) : [];
		return `you are ${['blue', 'red', 'green', 'yellow'][quarters[me] ?? 0]}`;
	},
	landlord: (v) => `Lap ${String(v.lap)} · trading ${v.trading ? 'on' : 'off'}`,
	spades: (v) => `game to ${String(v.target)} points`,
	'gin-rummy': (v) => `game to ${String(v.target)} points`,
	poker: (v) => `blinds ${Number(v.blind) / 2}/${String(v.blind)}`,
	dominoes: (v) => `Round ${String(v.round)} · game to ${String(v.target)} points`,
	mahjong: (v) => `Riichi · ${String(v.round)}`
};

export function subtitleFor(game: string, view: unknown, me: number): string {
	const f = subtitles[game];
	return f && view && typeof view === 'object' ? f(view as View, me) : '';
}
