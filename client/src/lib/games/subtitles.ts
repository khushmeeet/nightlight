// The game's part of a table's subtitle, after its pace and clock:
// "you play White", "Round 4 · game to 100 points".

type View = Record<string, unknown>;

const subtitles: Record<string, ((view: View, me: number) => string) | undefined> = {
	chess: (v, me) => `you play ${v.white === me ? 'White' : 'Black'}`,
	checkers: (_, me) => `you play ${me === 0 ? 'black' : 'red'}`,
	'four-in-a-row': (_, me) => `you play ${me === 0 ? 'blue' : 'black'}`,
	hearts: (v) => {
		const round = (Array.isArray(v.history) ? v.history.length : 0) + 1;
		return `Round ${round} · game to ${String(v.target)} points`;
	},
	eights: () => 'eights are wild'
};

export function subtitleFor(game: string, view: unknown, me: number): string {
	const f = subtitles[game];
	return f && view && typeof view === 'object' ? f(view as View, me) : '';
}
