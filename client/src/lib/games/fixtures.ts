// Positions saved from seeded random games by the server's own rules, as
// each seat sees them, with facts the server works out about them. They
// let the client's tests check the boards against the server: written
// by TestClientFixtures in server/internal/game/catalogue, and rewritten
// after a rules change with
//
//	go test ./internal/game/catalogue -run TestClientFixtures -update

export interface FixtureState<View = unknown, Facts = unknown> {
	/** How many moves into the game. */
	ply: number;
	/** The seat the view is for. */
	seat: number;
	toMove: number[];
	/** The seat's legal moves. */
	legal: string[];
	view: View;
	facts?: Facts;
}

export interface Fixture<View = unknown, Facts = unknown, StateFacts = unknown> {
	game: string;
	players: number;
	facts?: Facts;
	states: FixtureState<View, StateFacts>[];
}

const files = import.meta.glob<Fixture>('./fixtures/*.json', { eager: true, import: 'default' });

/** The saved games of one kind, at every table size saved. */
export function fixtures<View = unknown, Facts = unknown, StateFacts = unknown>(
	game: string
): Fixture<View, Facts, StateFacts>[] {
	const found = Object.values(files).filter((f) => f.game === game);
	if (found.length === 0) throw new Error(`no saved games of ${game}`);
	return found as Fixture<View, Facts, StateFacts>[];
}

/** A short name for a saved position, for test names. */
export const where = (f: Fixture, s: FixtureState) =>
	`${f.players} players, move ${s.ply}, seat ${s.seat}`;
