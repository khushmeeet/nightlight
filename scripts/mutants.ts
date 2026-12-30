// Checks that the tests catch the bugs they are there to catch.
//
// Each mutant below plants one known bug in the code, runs the tests
// that should catch it, and puts the code back. A mutant counts as
// caught only if the tests fail and every test it names is among the
// failures: a build error, or a failure somewhere else, doesn't count.
//
//   bun scripts/mutants.ts             run every mutant
//   bun scripts/mutants.ts clock db    run the mutants whose id contains "clock" or "db"
//   bun scripts/mutants.ts --check     only check every mutant still applies
//   bun scripts/mutants.ts --baseline  run each test command with no bug planted
//   bun scripts/mutants.ts --part=2/4  run the second quarter of them
//
// It needs Go, Bun and the database the server tests use
// (NIGHTLIGHT_TEST_DATABASE_URL, by default the one make db-up starts).
// The e2e mutants also build the web app and drive Chromium, as
// bun run test:server-e2e does. The whole run takes about half an hour.
// In CI, mutants.yml runs it in parts, and play.yml runs --check.
//
// When the code changes under a mutant, it stops applying and is reported
// as stale: update its find text to plant the same bug in the new code.
//
// The bugs are planted in a copy of the repository, made in a temporary
// folder from the files as they are now, uncommitted changes included,
// and removed at the end. The code you work on is never changed, so tests
// you run meanwhile don't meet a planted bug, and a run that is killed
// leaves nothing behind in it.

import {
	chmodSync,
	copyFileSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	readlinkSync,
	rmSync,
	symlinkSync,
	writeFileSync
} from 'node:fs';
import os from 'node:os';
import path from 'node:path';

/** The repository the mutants are written for. */
const source = path.resolve(import.meta.dirname, '..');
/** The copy they are planted in: see copyRepository. */
let work = '';

type Run = { dir: 'server' | 'client'; cmd: string[]; env?: Record<string, string> };

type Mutant = {
	id: string;
	goal: string;
	/** The bug, as a player or maintainer would see it. */
	bug: string;
	file: string;
	find: string;
	replace: string;
	run: Run;
	/** Tests that must be among the failures. */
	expect: string[];
};

const db = process.env.NIGHTLIGHT_TEST_DATABASE_URL ?? 'postgres://nightlight:nightlight@localhost:5433/nightlight?sslmode=disable';

const goTest = (...pkgs: string[]): Run => ({
	dir: 'server',
	cmd: ['go', 'test', '-count=1', '-timeout', '300s', ...pkgs],
	// CI is set so that a database test fails rather than skips.
	env: { NIGHTLIGHT_TEST_DATABASE_URL: db, CI: '1' }
});
const runtime = goTest('./internal/table', './internal/api', './cmd/nightlight');
/** The queries themselves, against a real Postgres. */
const queries = goTest('./internal/store', './cmd/nightlight');
/** Simulated players on the real tables, judged throughout: see server/internal/sim. */
const evenings = goTest('./internal/sim', '-sim.runs', '40');
/** People on the real server, over real connections: see server/internal/crowd. */
const crowd = goTest('./internal/crowd');
const engine = (pkg: string) => goTest(`./internal/game/${pkg}`, './internal/game/catalogue', './internal/table');
const spec = (file: string): Run => ({ dir: 'client', cmd: ['bunx', 'vitest', 'run', file] });
const e2e = (title: string): Run => ({ dir: 'client', cmd: ['bun', 'run', 'test:server-e2e', '-g', title] });

const lines = (...l: string[]) => l.join('\n');

const illegal = 'No illegal move is allowed';
const drops = 'Connections dropping';
const friends = 'Friends dropping';
const database = 'Database connectivity';
const restarts = 'Server restarts and crashes';
const others = 'Other edge cases';
const invalid = 'No table or game in a broken state';
const load = 'Many people at once, on the real server';

export const mutants: Mutant[] = [
	// No illegal move: the table ------------------------------------------
	{
		id: 'table-moves-for-whoever-is-to-move',
		goal: illegal,
		bug: 'A player can move when it is not their turn: the table plays the move for whoever is to move',
		file: 'server/internal/table/play.go',
		find: lines('\tif !slices.Contains(t.game.ToMove(), seat) {', '\t\treturn ErrNotYourTurn', '\t}'),
		replace: lines('\tif !slices.Contains(t.game.ToMove(), seat) {', '\t\tseat = t.game.ToMove()[0]', '\t}'),
		run: runtime,
		expect: ['TestEveryGameRefusesMovesItDidNotOffer']
	},
	{
		id: 'table-takes-stale-moves',
		goal: illegal,
		bug: 'A move made against an older position is applied to the current one',
		file: 'server/internal/table/play.go',
		find: '\tcase m.V > t.version || m.V < t.seats[c.seat].turnV:',
		replace: '\tcase m.V > t.version:',
		run: runtime,
		expect: ['TestMoveResentOnANewConnection']
	},

	// No illegal move: the game engines ------------------------------------
	{
		id: 'fourinarow-reads-03-as-3',
		goal: illegal,
		bug: 'Four in a Row takes "03" or "+3" for column 3, moves it never offered',
		file: 'server/internal/game/fourinarow/fourinarow.go',
		find: 'if err != nil || col < 0 || col >= Cols || strconv.Itoa(col) != move {',
		replace: 'if err != nil || col < 0 || col >= Cols {',
		run: engine('fourinarow'),
		expect: ['TestOnlyLegalMovesArePlayed']
	},
	{
		id: 'fourinarow-refusal-changes-game',
		goal: illegal,
		bug: 'A refused move (a full column) still passes the turn',
		file: 'server/internal/game/fourinarow/fourinarow.go',
		find: lines('\tif row < 0 {', '\t\treturn game.ErrIllegal'),
		replace: lines('\tif row < 0 {', '\t\tg.Turn = 1 - g.Turn', '\t\treturn game.ErrIllegal'),
		run: engine('fourinarow'),
		expect: ['TestOnlyLegalMovesArePlayed']
	},
	{
		id: 'fourinarow-offers-full-column',
		goal: illegal,
		bug: 'Four in a Row offers a full column, a move it then refuses',
		file: 'server/internal/game/fourinarow/fourinarow.go',
		find: '\t\tif g.Cells[Rows-1][c] == 0 {',
		replace: '\t\tif g.Cells[Rows-1][c] == 0 || c == 0 {',
		run: engine('fourinarow'),
		expect: ['TestOnlyLegalMovesArePlayed']
	},
	{
		id: 'fourinarow-offers-moves-out-of-turn',
		goal: illegal,
		bug: 'Four in a Row offers moves to the player who is waiting',
		file: 'server/internal/game/fourinarow/fourinarow.go',
		find: lines('\tif g.Over || seat != g.Turn {', '\t\treturn nil'),
		replace: lines('\tif g.Over {', '\t\treturn nil'),
		run: engine('fourinarow'),
		expect: ['TestOnlyLegalMovesArePlayed']
	},
	{
		id: 'go-reads-other-spellings',
		goal: illegal,
		bug: 'Go takes "D04" or "D+4" for D4, moves it never offered',
		file: 'server/internal/game/goban/goban.go',
		find: lines('\tif g.Name(p) != name {', '\t\treturn -1', '\t}', ''),
		replace: '',
		run: engine('goban'),
		expect: ['TestOnlyLegalMovesArePlayed']
	},
	{
		id: 'poker-takes-any-raise',
		goal: illegal,
		bug: 'Poker takes a raise of any amount, even a negative one',
		file: 'server/internal/game/poker/poker.go',
		find: '\tif !slices.Contains(g.Legal(seat), move) {',
		replace: '\tif !slices.Contains(g.Legal(seat), move) && !strings.HasPrefix(move, "raise:") {',
		run: engine('poker'),
		expect: ['TestOnlyLegalMovesArePlayed']
	},
	{
		id: 'chess-allows-moving-into-check',
		goal: illegal,
		bug: 'Chess offers, and so takes, moves that leave your own king in check',
		file: 'server/internal/game/chess/board.go',
		find: lines('\t\tnext := p.play(m)', '\t\tif !next.attacked(next.king(p.turn), next.turn) {'),
		replace: lines('\t\t_ = p.play(m)', '\t\t{'),
		run: goTest('./internal/game/chess'),
		expect: ['TestPerft']
	},

	// No illegal move: the boards in the web app ----------------------------
	{
		id: 'board-offers-full-column',
		goal: illegal,
		bug: 'The Four in a Row board lets you press a full column the server never offered',
		file: 'client/src/lib/games/FourInARow.svelte',
		find: '{@const legal = canMove && table.legal.includes(String(c))}',
		replace: '{@const legal = canMove}',
		run: spec('src/lib/games/FourInARow.svelte.spec.ts'),
		expect: ['drops a disc in a column that has room']
	},
	{
		id: 'board-sends-unoffered-chess-move',
		goal: illegal,
		bug: 'The chess board sends a move to any square you press after picking a piece',
		file: 'client/src/lib/games/Chess.svelte',
		find: lines('\t\t} else {', '\t\t\tselected = sources.has(sq) && selected !== sq ? sq : null;'),
		replace: lines('\t\t} else if (selected && !sources.has(sq)) {', '\t\t\tonmove(selected + sq);', '\t\t} else {', '\t\t\tselected = sources.has(sq) && selected !== sq ? sq : null;'),
		run: spec('src/lib/games/Chess.svelte.spec.ts'),
		expect: ['sends nothing for a square the piece can’t reach']
	},
	{
		id: 'e2e-board-offers-full-column',
		goal: illegal,
		bug: 'The Four in a Row board lets you press a full column (in the browser, against the real server)',
		file: 'client/src/lib/games/FourInARow.svelte',
		find: '{@const legal = canMove && table.legal.includes(String(c))}',
		replace: '{@const legal = canMove}',
		run: e2e('guests play to the end'),
		expect: ['guests play to the end, and the board only offers moves the server allows']
	},

	// Connections dropping -------------------------------------------------
	{
		id: 'move-replayed-after-reconnect',
		goal: drops,
		bug: 'A move sent again after a reconnect, because its ack was lost, is played twice',
		file: 'server/internal/table/play.go',
		find: lines('\tcase m.MoveID != "" && slices.Contains(t.moveIDs, m.MoveID):', '\t\t// Sent again after a reconnect; it was applied the first time.', '\t\tt.reply(c, m.Ref, nil)', ''),
		replace: '',
		run: runtime,
		expect: ['TestMoveIDs', 'TestMoveResentOnANewConnection', 'TestMoveResentAfterRestart']
	},
	{
		id: 'seat-held-only-5s',
		goal: drops,
		bug: 'A player whose connection drops loses their seat after 5 seconds instead of a minute',
		file: 'server/internal/table/table.go',
		find: '\tgracePeriod = time.Minute',
		replace: '\tgracePeriod = 5 * time.Second',
		run: runtime,
		expect: ['TestLeaverForfeits', 'TestDroppedPlayerReturnsAfterRestart']
	},
	{
		id: 'slow-client-holds-table',
		goal: drops,
		bug: 'A client that stops reading holds the whole table up instead of being cut off',
		file: 'server/internal/table/conn.go',
		find: lines('\tselect {', '\tcase c.out <- b:', '\tdefault:', '\t\tc.close("too slow")', '\t}'),
		replace: '\tc.out <- b',
		run: runtime,
		expect: ['TestSlowClientIsDropped']
	},
	{
		id: 'client-never-reconnects',
		goal: drops,
		bug: 'The app shows "Reconnecting…" after a drop but never tries again',
		file: 'client/src/lib/live.svelte.ts',
		find: '\t\tthis.#retryTimer = setTimeout(() => this.#connect(), wait);',
		replace: '',
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['reconnects after a drop, waiting longer each time up to 30 seconds']
	},
	{
		id: 'e2e-client-never-reconnects',
		goal: drops,
		bug: 'The app never reconnects after a drop (in the browser, against the real server)',
		file: 'client/src/lib/live.svelte.ts',
		find: '\t\tthis.#retryTimer = setTimeout(() => this.#connect(), wait);',
		replace: '',
		run: e2e('a dropped connection'),
		expect: ['a dropped connection and a reload lose nothing']
	},
	{
		id: 'client-backoff-uncapped',
		goal: drops,
		bug: 'The app waits longer and longer between tries with no cap, minutes or hours',
		file: 'client/src/lib/live.svelte.ts',
		find: 'Math.min(30, 2 ** this.#retry)',
		replace: '2 ** this.#retry',
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['reconnects after a drop, waiting longer each time up to 30 seconds']
	},
	{
		id: 'client-backoff-never-resets',
		goal: drops,
		bug: 'After one long outage, every later drop waits the longest time',
		file: 'client/src/lib/live.svelte.ts',
		find: lines('\t\t\t\tclearTimeout(this.#welcomeTimer);', '\t\t\t\tthis.#retry = 0;'),
		replace: '\t\t\t\tclearTimeout(this.#welcomeTimer);',
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['reconnects after a drop, waiting longer each time up to 30 seconds']
	},
	{
		id: 'client-trusts-dead-socket',
		goal: drops,
		bug: 'On a dead network the app waits for the browser to notice, which can take minutes',
		file: 'client/src/lib/live.svelte.ts',
		find: 'setTimeout(() => this.#lost(ws, \'\'), 10_000)',
		replace: 'setTimeout(() => ws.close(), 10_000)',
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['pings, and treats a connection that stops answering as dropped']
	},
	{
		id: 'client-ignores-network-back',
		goal: drops,
		bug: 'When the network or the tab comes back, the app waits out its backoff instead of trying at once',
		file: 'client/src/lib/live.svelte.ts',
		find: lines('\t\t\tclearTimeout(this.#retryTimer);', '\t\t\tthis.#connect();', '\t\t} else if'),
		replace: '\t\t} else if',
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['reconnects at once when the network or the tab comes back']
	},
	{
		id: 'client-keeps-requests-hanging',
		goal: drops,
		bug: 'A move sent just before a drop is never answered: the button spins for ever',
		file: 'client/src/lib/live.svelte.ts',
		find: lines("\t\tthis.#failPending('The connection dropped.');", '\t\tif (this.#stopped'),
		replace: '\t\tif (this.#stopped',
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['fails waiting requests when the connection drops, and refuses new ones until it is back']
	},
	{
		id: 'client-fights-other-tab',
		goal: drops,
		bug: 'Two tabs open on one table take it back from each other for ever',
		file: 'client/src/lib/live.svelte.ts',
		find: "if (reason === 'replaced') {",
		replace: "if (reason === 'replaced-elsewhere') {",
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['does not fight another tab for the table, but can take it back']
	},
	{
		id: 'client-retries-refused-hello',
		goal: drops,
		bug: 'An app whose pass has run out keeps reconnecting for ever instead of saying so',
		file: 'client/src/lib/live.svelte.ts',
		find: "if (m.type === 'error' && !welcomed) {",
		replace: "if (m.type === 'error' && !welcomed && m.ref === 'never') {",
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['stops for good when the server refuses the hello']
	},

	// Friends dropping -----------------------------------------------------
	{
		id: 'friends-never-see-you-go',
		goal: friends,
		bug: 'Friends keep seeing you online and at your table after your connection drops',
		file: 'server/internal/table/table.go',
		find: '\t\t\tp.Disconnected(s.player.UserID, t.slug)',
		replace: '',
		run: runtime,
		expect: ['TestFriendsSeeATableConnectionComeAndGo', 'TestPresenceFollowsConnections']
	},

	// Database connectivity ------------------------------------------------
	{
		id: 'db-outage-signs-players-out',
		goal: database,
		bug: 'While the database is down, reconnecting players are told their session has ended, and their app gives up',
		file: 'server/internal/api/tables.go',
		find: lines('\tif errors.Is(err, store.ErrNotFound) {', '\t\treturn table.Player{}, table.ErrUnauthorized'),
		replace: lines('\tif err != nil {', '\t\treturn table.Player{}, table.ErrUnauthorized'),
		run: runtime,
		expect: ['TestLiveThroughDatabaseOutage']
	},
	{
		id: 'db-outage-closes-as-unauthorized',
		goal: database,
		bug: 'A connection refused because the database is down is closed as unauthorized, so the app gives up',
		file: 'server/internal/table/conn.go',
		find: '\t\tws.Close(websocket.StatusTryAgainLater, "try again")',
		replace: '\t\tws.Close(websocket.StatusPolicyViolation, "unauthorized")',
		run: runtime,
		expect: ['TestLiveThroughDatabaseOutage']
	},
	{
		id: 'unsaved-move-announced',
		goal: database,
		bug: 'A move that could not be saved is announced anyway, and lost if the server then restarts',
		file: 'server/internal/table/play.go',
		find: lines(
			'\t\tif before != nil {',
			'\t\t\tif err := t.restore(before); err != nil {',
			'\t\t\t\tt.log.Error("undo unsaved move", "err", err)',
			'\t\t\t}',
			'\t\t\tt.draw = draw // not in the snapshot, and still on offer',
			'\t\t\t// The move may be stored all the same, if only the answer was',
			'\t\t\t// lost. Store the game without it again soon.',
			'\t\t\tt.saveDue = time.Now().Add(saveRetry)',
			'\t\t}',
			'\t\treturn ErrSaveFailed',
			''
		),
		replace: '\t\t_ = before\n',
		run: runtime,
		expect: ['TestUnsavedMoveIsRefused', 'TestWinningMoveThatCantBeSaved', 'TestLiveThroughDatabaseOutage']
	},
	{
		id: 'db-outage-reported-as-gone',
		goal: database,
		bug: 'A saved table that can\'t be loaded while the database is down is reported as gone for good',
		file: 'server/internal/table/registry.go',
		find: lines('\tif errors.Is(err, store.ErrNotFound) {', '\t\treturn nil, ErrNotFound', '\t}', '\tif err != nil {', '\t\treturn nil, err', '\t}', '\tvar head struct {'),
		replace: lines('\tif errors.Is(err, store.ErrNotFound) || err != nil {', '\t\treturn nil, ErrNotFound', '\t}', '\tvar head struct {'),
		run: runtime,
		expect: ['TestDatabaseDownWhileLoading']
	},
	{
		id: 'slow-game-sleeps-unsaved',
		goal: database,
		bug: 'A slow game goes to sleep even though it couldn\'t be saved, and is lost',
		file: 'server/internal/table/persist.go',
		find: lines('\t\tt.log.Error("save table before sleeping", "err", err)', '\t\tt.emptySince = time.Now()', '\t\treturn', '\t}'),
		replace: lines('\t\tt.log.Error("save table before sleeping", "err", err)', '\t}'),
		run: runtime,
		expect: ['TestSlowGameStaysAwakeWhileDatabaseDown']
	},
	{
		id: 'guest-games-need-db',
		goal: database,
		bug: 'Guests\' games, which are never stored, stop when the database is down',
		file: 'server/internal/table/persist.go',
		find: lines('\tif !t.hasMember() {', '\t\tif t.stored {'),
		replace: lines('\tif !t.hasMember() && false {', '\t\tif t.stored {'),
		run: runtime,
		expect: ['TestGuestGamesCarryOnWhileDatabaseDown', 'TestLiveThroughDatabaseOutage']
	},

	// Server restarts and crashes ------------------------------------------
	{
		id: 'restart-loses-member-games',
		goal: restarts,
		bug: 'A deploy ends members\' games instead of saving them',
		file: 'server/internal/table/registry.go',
		find: '\t\t\tif r.store == nil || !t.hasMember() {',
		replace: '\t\t\tif true {',
		run: runtime,
		expect: ['TestLiveAcrossRestart', 'TestServerRestartsAndCrashes', 'TestMemberGamesSurviveRestart']
	},
	{
		id: 'e2e-restart-loses-member-games',
		goal: restarts,
		bug: 'A deploy ends members\' games (in the browser, against the real server)',
		file: 'server/internal/table/registry.go',
		find: '\t\t\tif r.store == nil || !t.hasMember() {',
		replace: '\t\t\tif true {',
		run: e2e('members play on through a deploy and a crash'),
		expect: ['members play on through a deploy and a crash']
	},
	{
		id: 'restart-leaves-guests-waiting',
		goal: restarts,
		bug: 'Guests whose table a restart loses aren\'t told, and their app reconnects to nothing',
		file: 'server/internal/table/registry.go',
		find: lines('\t\t\t\tt.close("restarting")', '\t\t\t\treturn'),
		replace: lines('\t\t\t\tt.stop()', '\t\t\t\treturn'),
		run: runtime,
		expect: ['TestLiveAcrossRestart', 'TestServerRestartsAndCrashes']
	},
	{
		id: 'e2e-restart-leaves-guests-waiting',
		goal: restarts,
		bug: 'Guests aren\'t told a restart lost their table (in the browser, against the real server)',
		file: 'server/internal/table/registry.go',
		find: lines('\t\t\t\tt.close("restarting")', '\t\t\t\treturn'),
		replace: lines('\t\t\t\tt.stop()', '\t\t\t\treturn'),
		run: e2e('guests are told when a restart loses their table'),
		expect: ['guests are told when a restart loses their table']
	},
	{
		id: 'exit-before-guests-are-told',
		goal: restarts,
		bug: 'The server exits before it has told guests a restart lost their table, so their app reconnects to nothing',
		file: 'server/internal/table/conn.go',
		find: '\tr.startWriter(c, readerDone)',
		replace: '\tgo c.writeLoop(readerDone, func() {})',
		run: runtime,
		expect: ['TestShutdownTellsGuestsBeforeExiting']
	},
	{
		id: 'restart-refunds-thinking-time',
		goal: restarts,
		bug: 'A restart gives a player back the time they had spent thinking on their move',
		file: 'server/internal/table/registry.go',
		find: lines('\t\t\tt.chargeClocks(time.Now())', '\t\t\t// Every announced move'),
		replace: '\t\t\t// Every announced move',
		run: runtime,
		expect: ['TestClockAcrossRestart', 'TestClockRunsOutAcrossRestart']
	},
	{
		id: 'crash-replays-acked-move',
		goal: restarts,
		bug: 'A move saved just before a crash is played again when the app resends it',
		file: 'server/internal/table/play.go',
		find: lines(
			'\t\tif m.MoveID != "" {',
			'\t\t\t// Noted before the move is saved, so that it is saved with',
			'\t\t\t// it: after a crash, an app sending the move again is told it',
			'\t\t\t// was played.',
			'\t\t\tt.moveIDs = append(t.moveIDs, m.MoveID)',
			'\t\t}',
			'\t\terr := t.play(c.seat, m.Move)',
			'\t\tif m.MoveID != "" {',
			'\t\t\tif err != nil {',
			'\t\t\t\tt.moveIDs = t.moveIDs[:len(t.moveIDs)-1]',
			'\t\t\t} else if len(t.moveIDs) > recentMoveIDs {',
			'\t\t\t\tt.moveIDs = t.moveIDs[1:]',
			'\t\t\t}',
			'\t\t}'
		),
		replace: lines(
			'\t\terr := t.play(c.seat, m.Move)',
			'\t\tif err == nil && m.MoveID != "" {',
			'\t\t\tt.moveIDs = append(t.moveIDs, m.MoveID)',
			'\t\t\tif len(t.moveIDs) > recentMoveIDs {',
			'\t\t\t\tt.moveIDs = t.moveIDs[1:]',
			'\t\t\t}',
			'\t\t}'
		),
		run: runtime,
		expect: ['TestMoveResentAfterRestart', 'TestServerRestartsAndCrashes']
	},
	{
		id: 'restart-counts-plays-again',
		goal: restarts,
		bug: 'Every restart counts a finished game\'s plays again',
		file: 'server/internal/store/tables.go',
		find: "\t\tif t.Phase == phaseFinished && was != phaseFinished {",
		replace: "\t\tif t.Phase == phaseFinished {",
		run: queries,
		expect: ['TestPlayCounts', 'TestServerRestartsAndCrashes']
	},
	{
		id: 'refused-end-still-counts',
		goal: restarts,
		bug: 'A winning move that was stored but refused, as the answer was lost, counts a play, and counts again when it is made again',
		file: 'server/internal/store/tables.go',
		find: "\t\tif was == phaseFinished && t.Phase != phaseFinished {",
		replace: "\t\tif false {",
		run: queries,
		expect: ['TestPlayCounts']
	},
	{
		id: 'outage-loses-the-end',
		goal: database,
		bug: 'A finished table closes on time during an outage, so its end is never stored and its plays never count',
		file: 'server/internal/table/table.go',
		find: lines('\tif !t.saveDue.IsZero() {', '\t\tat = at.Add(liveIdle)'),
		replace: lines('\tif false {', '\t\tat = at.Add(liveIdle)'),
		run: runtime,
		expect: ['TestPlaysCountExactlyOnce']
	},
	{
		id: 'crash-between-win-and-end',
		goal: restarts,
		bug: 'The winning move is saved before the end of the game, so a crash between the two leaves a game nobody can move in',
		file: 'server/internal/table/play.go',
		find: lines('\tif res != nil {', '\t\tt.end(res)', '\t}', '\tif err := t.save(res != nil); err != nil {'),
		replace: lines('\tif err := t.save(false); err == nil && res != nil {', '\t\tt.finish(res)', '\t\treturn nil', '\t} else if err != nil {'),
		run: runtime,
		expect: ['TestWinningMoveSurvivesACrash']
	},
	{
		id: 'stuck-game-stays-stuck',
		goal: restarts,
		bug: 'A game stored as over but still being played is loaded that way, and never ends',
		file: 'server/internal/table/persist.go',
		find: '\t\tif res := t.game.Result(); res != nil {',
		replace: '\t\tif res := t.game.Result(); res != nil && false {',
		run: runtime,
		expect: ['TestStuckGameIsFinished']
	},
	{
		id: 'panic-loses-member-game',
		goal: restarts,
		bug: 'One panic in a game\'s rules ends a member\'s game for good instead of going back to its last save',
		file: 'server/internal/table/persist.go',
		find: '\tif t.stored && t.reg.panicked(t.slug) < maxPanics {',
		replace: '\tif false {',
		run: runtime,
		expect: ['TestMemberGameSurvivesAPanic']
	},
	{
		id: 'panic-reloads-for-ever',
		goal: restarts,
		bug: 'A game that panics whenever it is played on is loaded again for ever',
		file: 'server/internal/table/persist.go',
		find: '\tif t.stored && t.reg.panicked(t.slug) < maxPanics {',
		replace: '\tif t.stored {',
		run: runtime,
		expect: ['TestTableThatKeepsPanickingIsClosed']
	},
	{
		id: 'shutdown-waits-for-loading-table',
		goal: restarts,
		bug: 'A table that finishes loading as the server stops is started anyway, and the deploy waits for it until its deadline',
		file: 'server/internal/table/registry.go',
		find: '\t\tif err == nil && r.closing {',
		replace: '\t\tif err == nil && r.closing && false {',
		run: runtime,
		expect: ['TestShutdownWhileATableLoads']
	},
	{
		id: 'restart-never-times-out-absent',
		goal: restarts,
		bug: 'After a restart, players who never come back are never timed out, and the game waits for ever',
		file: 'server/internal/table/persist.go',
		find: lines('\t\t\ts.awaySince = now', '\t\t}', '\t}', '\tt.stored = true'),
		replace: lines('\t\t\t_ = s', '\t\t}', '\t}', '\tt.stored = true'),
		run: runtime,
		expect: ['TestMemberGamesSurviveRestart']
	},
	{
		id: 'hold-runs-out-while-table-empty',
		goal: drops,
		bug: 'Players lose a seat whose minute ran out while nobody was at the table, such as across a restart',
		file: 'server/internal/table/table.go',
		find: '\t\t\tt.seats[j].awaySince = t.seats[j].awaySince.Add(paused)',
		replace: '\t\t\t_ = paused',
		run: runtime,
		expect: ['TestBothBackAfterEveryoneAway']
	},
	{
		id: 'client-reconnects-to-closed-table',
		goal: restarts,
		bug: 'The app keeps reconnecting to a table the server said has closed',
		file: 'client/src/lib/live.svelte.ts',
		find: lines("\t\t\t\tthis.phase = 'closed';", '\t\t\t\tthis.#end(m.reason);'),
		replace: "\t\t\t\tthis.phase = 'closed';",
		run: spec('src/lib/live.svelte.spec.ts'),
		expect: ['stops for good when the table closes, and says why']
	},

	// Other edge cases -----------------------------------------------------
	{
		id: 'full-table-takes-a-seat',
		goal: others,
		bug: 'Joining a full table takes someone\'s seat',
		file: 'server/internal/table/table.go',
		find: lines('\t\tif want < 0 {', '\t\t\treturn -1, ErrFull', '\t\t}'),
		replace: lines('\t\tif want < 0 {', '\t\t\twant = len(t.seats) - 1', '\t\t}'),
		run: runtime,
		expect: ['TestOnlyOneJoinGetsTheLastSeat']
	},

	{
		id: 'anyone-removes-players',
		goal: others,
		bug: 'Any player in the waiting room can throw another one out',
		file: 'server/internal/table/table.go',
		find: lines('\t\tcase !t.isHost(by):', '\t\t\treturn ErrNotHost', '\t\tcase t.phase != PhaseLobby:', '\t\t\treturn ErrStarted', '\t\tcase i < 0'),
		replace: lines('\t\tcase t.phase != PhaseLobby:', '\t\t\treturn ErrStarted', '\t\tcase i < 0'),
		run: runtime,
		expect: ['TestHostRemovesAPlayer', 'TestRemovedGuestHasNoSeat']
	},
	{
		id: 'host-removes-a-newcomer',
		goal: others,
		bug: 'The host removes whoever has the seat by now, not the player they saw there',
		file: 'server/internal/table/table.go',
		find: ' || t.seats[i].player.Name != name:',
		replace: ':',
		run: runtime,
		expect: ['TestHostRemovesAPlayer']
	},

	{
		id: 'slow-game-waits-for-ever',
		goal: others,
		bug: 'A slow game waits for ever for someone who quit',
		file: 'server/internal/table/play.go',
		find: '\tif t.setup.Pace != PaceSlow || t.phase',
		replace: '\tif true || t.phase',
		run: runtime,
		expect: ['TestSlowGameTimeLimit', 'TestSlowGameGoesOnWithoutALatePlayer']
	},
	{
		id: 'waking-a-game-gives-more-time',
		goal: others,
		bug: 'Each time a sleeping slow game is looked at, the player it waits for gets three more days',
		file: 'server/internal/table/persist.go',
		find: '; s.turnAt.IsZero() {',
		replace: '; true {',
		run: runtime,
		expect: ['TestSlowGameTimeLimit']
	},
	{
		id: 'slow-limit-with-nobody-waiting',
		goal: others,
		bug: 'A slow game against bots ends if the player is away for three days',
		file: 'server/internal/table/play.go',
		find: '\t\tif j != i && in(j) {',
		replace: '\t\tif j != i {',
		run: runtime,
		expect: ['TestNobodyWaitingNoLimit']
	},

	{
		id: 'claims-shown-to-all',
		goal: others,
		bug: 'Everyone at a Mahjong table is told which players could claim a discard',
		file: 'server/internal/table/play.go',
		find: 'toMove := game.ToMoveFor(t.game, i); toMove != nil',
		replace: 'toMove := t.game.ToMove(); toMove != nil',
		run: runtime,
		expect: ['TestHiddenTurns']
	},
	{
		id: 'passes-shown-to-all',
		goal: others,
		bug: 'Once a player passes on a discard, the others are told who it was',
		file: 'server/internal/table/play.go',
		find: 'V: t.version, Hidden: hidden}',
		replace: 'V: t.version, Hidden: hidden && false}',
		run: runtime,
		expect: ['TestHiddenTurns']
	},
	{
		id: 'claims-not-secret',
		goal: others,
		bug: "Mahjong doesn't say that claims are secret",
		file: 'server/internal/game/mahjong/mahjong.go',
		find: 'HidesTurns() bool { return g.Phase == PhaseCall }',
		replace: 'HidesTurns() bool { return false }',
		run: goTest('./internal/game/mahjong', './internal/judge'),
		expect: ['TestClaimsAreSecret', 'TestEveryPositionHolds']
	},

	// Broken states, found by simulated players ------------------------------
	// Most of these were real, and found this way. TestEvenings knows nothing
	// of them, only what every table and game promises.
	{
		id: 'evenings-rematch-forgotten',
		goal: invalid,
		bug: 'After a crash, asking for a rematch again opens a second one, and the players end up at different tables',
		file: 'server/internal/table/play.go',
		find: lines('\t\t// sent to a second rematch.', '\t\tt.trySave(false)'),
		replace: '\t\t// sent to a second rematch.',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-failed-save-not-retried',
		goal: invalid,
		bug: 'What could not be saved during an outage stays unsaved after it, so a crash later brings a finished game back',
		file: 'server/internal/table/persist.go',
		find: lines('\t\tt.log.Error("save table", "err", err)', '\t\tt.saveDue = time.Now().Add(saveRetry)'),
		replace: '\t\tt.log.Error("save table", "err", err)',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-refused-move-kept',
		goal: invalid,
		bug: "A move refused because the database's answer was lost stays stored, and a crash brings it back",
		file: 'server/internal/table/play.go',
		find: lines('\t\t\t// lost. Store the game without it again soon.', '\t\t\tt.saveDue = time.Now().Add(saveRetry)'),
		replace: '\t\t\t// lost. Store the game without it again soon.',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-draw-offer-stays-on-screen',
		goal: invalid,
		bug: 'A move withdraws a draw offer without telling anyone: both screens go on showing it, and nobody can answer it or offer again',
		file: 'server/internal/table/play.go',
		find: '\tif draw.from >= 0 {',
		replace: '\tif false {',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-unsaved-move-withdraws-draw',
		goal: invalid,
		bug: 'A move that could not be saved, and so never happened, withdraws the draw offer all the same',
		file: 'server/internal/table/play.go',
		find: '\t\t\tt.draw = draw // not in the snapshot, and still on offer',
		replace: '',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-former-player-in-rematch',
		goal: invalid,
		bug: 'A rematch keeps a seat for someone who deleted their account, and can never start',
		file: 'server/internal/table/play.go',
		find: '!s.bot && !s.player.isFormer() {',
		replace: '!s.bot {',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-live-game-kept-for-ever',
		goal: invalid,
		bug: 'A live game that nobody comes back to after a restart is stored for ever',
		file: 'server/internal/table/table.go',
		find: '\t\tat = time.Now().Add(liveIdle)',
		replace: '\t\treturn nil',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-seat-lost-early',
		goal: invalid,
		bug: 'A player whose connection drops for half a minute loses their seat',
		file: 'server/internal/table/table.go',
		find: '\tgracePeriod = time.Minute',
		replace: '\tgracePeriod = 25 * time.Second',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-card-lost',
		goal: invalid,
		bug: 'Crazy Eights loses a card each time the discards become the stock',
		file: 'server/internal/game/eights/eights.go',
		find: '\tg.Stock = slices.Clone(g.Discard[:top])',
		replace: '\tg.Stock = slices.Clone(g.Discard[min(1, top):top])',
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'evenings-hand-shown',
		goal: invalid,
		bug: "Crazy Eights sends a player the other's hand when only two are playing",
		file: 'server/internal/game/eights/eights.go',
		find: lines('\tif g.Over {', '\t\tv.Hands = g.Hands'),
		replace: lines('\tif g.Over || g.playing() == 2 {', '\t\tv.Hands = g.Hands'),
		run: evenings,
		expect: ['TestEvenings']
	},
	{
		id: 'dominoes-nobody-can-lead',
		goal: invalid,
		bug: 'When nobody is dealt a double, the first player must lead a tile that does not exist',
		file: 'server/internal/game/dominoes/dominoes.go',
		find: 'if seat < 0 || better(t, best) {',
		replace: 'if best == (Tile{}) && seat < 0 { best, seat = Tile{-1, -1}, 0 }; if better(t, best) {',
		run: engine('dominoes'),
		expect: ['TestNobodyHoldsADouble']
	},
	{
		id: 'seats-forgotten-after-outage',
		goal: database,
		bug: "Seats that could not be saved are left out of the next save, so the database doesn't know who is playing",
		file: 'server/internal/table/persist.go',
		find: '\tif err := t.store(t.seatsBehind.Load()); err != nil {',
		replace: '\tif err := t.store(full); err != nil {',
		run: runtime,
		expect: ['TestUnsavedChangesAreRetried', 'TestSeatsMissedAreSavedWithTheNextMove']
	},
	{
		id: 'live-gone-while-seat-unsaved',
		goal: database,
		bug: 'A member who joined while the database was too slow to store it is told the table is gone, for good',
		file: 'server/internal/api/tables.go',
		find: 's.tables.Seated(ctx, slug, p) {',
		replace: 's.tables.Seated(ctx, slug, p) && false {',
		run: runtime,
		expect: ['TestMemberWhoseSeatIsntStoredYet']
	},
	{
		id: 'deleted-account-left-at-a-table',
		goal: database,
		bug: "An account is deleted though one of its tables couldn't be read, and that table can never be saved again",
		file: 'server/internal/table/registry.go',
		find: lines('\t\t\tcontinue // ended meanwhile', '\t\t}', '\t\tif err != nil {', '\t\t\treturn err'),
		replace: lines('\t\t\tcontinue // ended meanwhile', '\t\t}', '\t\tif err != nil {', '\t\t\tcontinue'),
		run: runtime,
		expect: ['TestRemoveMemberFromATableThatWontLoad']
	},
	{
		id: 'seat-the-store-missed',
		goal: database,
		bug: "A member who joined during an outage can't find the game, and can delete their account while still at the table",
		file: 'server/internal/table/registry.go',
		find: '\t\tif !inStore || t.seatsBehind.Load() {',
		replace: '\t\tif _ = t; !inStore {',
		run: runtime,
		expect: ['TestSeatTheStoreMissed']
	},
	{
		id: 'deleted-account-still-stored',
		goal: database,
		bug: 'An account is deleted though the database still seats it, so after a crash the table names someone who does not exist',
		file: 'server/internal/table/registry.go',
		find: '\t\t\t\treturn t.save(true) // the store still has them there',
		replace: '\t\t\t\treturn nil',
		run: runtime,
		expect: ['TestRemoveMemberThatCantBeSaved']
	},

	// What only shows on the real server -------------------------------------
	{
		id: 'passwords-all-at-once',
		goal: load,
		bug: 'When many people sign in at once, the server runs out of memory and is killed, with every game on it',
		file: 'server/internal/auth/password.go',
		find: 'var turns = make(chan struct{}, runtime.GOMAXPROCS(0))',
		replace: 'var turns = make(chan struct{}, 100*runtime.GOMAXPROCS(0))',
		run: goTest('./internal/auth'),
		expect: ['TestPasswordsTakeTurns']
	},
	{
		id: 'request-never-arrives',
		goal: load,
		bug: 'A request that breaks off halfway holds its connection for ever, and each deploy up until its deadline',
		file: 'server/cmd/nightlight/main.go',
		find: 'limitBodies(mux)',
		replace: 'mux',
		run: goTest('./cmd/nightlight'),
		expect: ['TestRequestsThatNeverArrive']
	},
	{
		id: 'slow-stockfish-given-up',
		goal: load,
		bug: 'On a busy machine Stockfish is stopped before it has started, every minute, and never plays',
		file: 'server/internal/stockfish/stockfish.go',
		find: 'ctx, cancel := context.WithTimeout(ctx, startTimeout)',
		replace: '_ = startTimeout\n\tctx, cancel := context.WithTimeout(ctx, answerTimeout)',
		run: goTest('./internal/stockfish'),
		expect: ['TestSlowStart']
	},
	{
		id: 'bad-text-fails',
		goal: load,
		bug: 'A zero byte in a link or a form is reported as "something went wrong on our side", and logged as an error',
		file: 'server/internal/store/store.go',
		find: 'pgErr.Code == "22021" ||',
		replace: '',
		run: goTest('./internal/api'),
		expect: ['TestTextTheDatabaseCannotHold']
	},
	{
		id: 'refused-as-the-table-goes',
		goal: drops,
		bug: 'Someone who connects just as the table closes is refused, as if their pass had run out',
		file: 'server/internal/table/conn.go',
		find: 'case errors.Is(err, ErrNotFound), errors.Is(err, ErrNotSeated):',
		replace: 'case errors.Is(err, ErrNotSeated):',
		run: goTest('./internal/table'),
		expect: ['TestTableGoesAsSomeoneConnects']
	},
	{
		id: 'crowd-moves-not-saved',
		goal: load,
		bug: 'Moves are acked without being saved, and a crash takes them back',
		file: 'server/internal/table/play.go',
		find: 'if err := t.save(res != nil); err != nil {',
		replace: 'if err := error(nil); err != nil {',
		run: crowd,
		expect: ['TestCrowd']
	},
	{
		id: 'crowd-connections-leak',
		goal: load,
		bug: 'Connections to tables are never closed at the server\'s end, until it runs out of them',
		file: 'server/internal/table/conn.go',
		find: '\tdefer ws.CloseNow()\n',
		replace: '',
		run: crowd,
		expect: ['TestCrowd']
	}
];

// The runner ---------------------------------------------------------------

type Outcome = 'caught' | 'caught elsewhere' | 'survived' | 'broken' | 'stale';

const strip = (s: string) => s.replace(/\x1b\[[0-9;]*[A-Za-z]/g, '');

/** The failed tests in a run's output: Go's, Vitest's and Playwright's. */
function failures(out: string): string[] {
	const found = new Set<string>();
	for (const line of strip(out).split('\n')) {
		let m = line.match(/^\s*--- FAIL: (\S+)/);
		if (m) found.add(m[1].split('/')[0]);
		m = line.match(/^\s*FAIL\s+.*?\.spec\.ts(?::\d+)?\s+>\s+(.+)$/);
		if (m) found.add(m[1].split(' > ').at(-1)!.trim());
		m = line.match(/^\s*×\s+(.+?)(?:\s+\d+ms)?$/);
		if (m) found.add(m[1].trim());
		m = line.match(/^\s*✘\s+\d+\s+\S+\s+›\s+(.*?)(?:\s+\([\d.]+m?s\))?$/);
		if (m) found.add(m[1].trim());
	}
	return [...found];
}

async function run(r: Run): Promise<{ code: number; out: string }> {
	const proc = Bun.spawn(r.cmd, {
		cwd: path.join(work, r.dir),
		env: {
			...process.env,
			...r.env,
			// The browser tests build the server here rather than in the
			// temporary folder they share with runs outside the copy.
			NIGHTLIGHT_E2E_BIN: path.join(work, 'e2e-bin', 'nightlight'),
			FORCE_COLOR: '0'
		},
		stdout: 'pipe',
		stderr: 'pipe'
	});
	const [out, err] = await Promise.all([new Response(proc.stdout).text(), new Response(proc.stderr).text()]);
	return { code: await proc.exited, out: out + '\n' + err };
}

/**
 * copyRepository copies the repository's files, as git sees them now,
 * tracked or new but not ignored, into a new temporary folder. Ignored
 * files, such as node_modules and builds, are left out.
 */
function copyRepository(): string {
	const list = Bun.spawnSync(['git', 'ls-files', '-z', '--cached', '--others', '--exclude-standard'], { cwd: source });
	if (!list.success) throw new Error(`git ls-files: ${list.stderr.toString()}`);
	const dir = mkdtempSync(path.join(os.tmpdir(), 'nightlight-mutants-'));
	for (const f of new Set(list.stdout.toString().split('\0').filter(Boolean))) {
		const from = path.join(source, f);
		const to = path.join(dir, f);
		let st;
		try {
			st = lstatSync(from);
		} catch {
			continue; // deleted, but not yet in a commit
		}
		mkdirSync(path.dirname(to), { recursive: true });
		if (st.isSymbolicLink()) {
			symlinkSync(readlinkSync(from), to);
		} else if (st.isFile()) {
			copyFileSync(from, to);
			chmodSync(to, st.mode);
		}
	}
	return dir;
}

function removeCopy() {
	if (work) rmSync(work, { recursive: true, force: true });
	work = '';
}
for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP'] as const) {
	process.on(sig, () => {
		removeCopy();
		process.exit(130);
	});
}
process.on('exit', removeCopy);

// Each mutant is planted in the copy and taken out again before the
// next, so every one starts from the code as it was copied.
let planted: { file: string; original: string } | null = null;
function unplant() {
	if (planted) writeFileSync(planted.file, planted.original);
	planted = null;
}

function plant(m: Mutant): boolean {
	const file = path.join(work, m.file);
	const original = readFileSync(file, 'utf8');
	if (original.split(m.find).length !== 2) return false;
	planted = { file, original };
	writeFileSync(file, original.replace(m.find, () => m.replace));
	return true;
}

async function main() {
	const args = process.argv.slice(2);
	const filters = args.filter((a) => !a.startsWith('--'));
	let chosen = mutants.filter((m) => !filters.length || filters.some((f) => m.id.includes(f)));
	const part = args.find((a) => a.startsWith('--part'));
	if (part) {
		const [n, of] = part.replace('--part=', '').split('/').map(Number);
		if (!(Number.isInteger(n) && Number.isInteger(of) && n >= 1 && n <= of)) {
			console.log(`${part}: say which part of how many, such as --part=2/4`);
			process.exit(1);
		}
		// Every so many, as those next to each other tend to take as long.
		chosen = chosen.filter((_, i) => i % of === n - 1);
	}

	work = copyRepository();
	console.log(`planting bugs in a copy at ${work}`);
	// The copy has no node_modules, which git ignores; install them for
	// the client's tests.
	if (!args.includes('--check') && chosen.some((m) => m.run.dir === 'client')) {
		const install = await run({ dir: 'client', cmd: ['bun', 'install', '--frozen-lockfile'] });
		if (install.code !== 0) {
			console.log(strip(install.out));
			process.exit(1);
		}
	}

	if (args.includes('--baseline')) {
		const seen = new Set<string>();
		let ok = true;
		for (const m of chosen) {
			const key = m.run.dir + ' ' + m.run.cmd.join(' ');
			if (seen.has(key)) continue;
			seen.add(key);
			const { code, out } = await run(m.run);
			console.log(`${code === 0 ? 'pass' : 'FAIL'}  ${key}`);
			if (code !== 0) {
				ok = false;
				console.log(out.slice(-4000));
			}
		}
		process.exit(ok ? 0 : 1);
	}

	const results: { m: Mutant; outcome: Outcome; failed: string[] }[] = [];
	for (const m of chosen) {
		if (!plant(m)) {
			results.push({ m, outcome: 'stale', failed: [] });
			console.log(`stale             ${m.id}: the code it changes has moved`);
			continue;
		}
		if (args.includes('--check')) {
			unplant();
			console.log(`applies           ${m.id}`);
			continue;
		}
		let res;
		try {
			res = await run(m.run);
		} finally {
			unplant();
		}
		const failed = failures(res.out);
		const outcome: Outcome =
			res.code === 0
				? 'survived'
				: m.expect.every((e) => failed.includes(e))
					? 'caught'
					: failed.length
						? 'caught elsewhere'
						: 'broken';
		results.push({ m, outcome, failed });
		console.log(`${outcome.padEnd(18)}${m.id}${failed.length ? `: ${failed.join(', ')}` : ''}`);
		if (outcome === 'broken' || outcome === 'caught elsewhere') console.log(strip(res.out).slice(-3000));
	}
	if (args.includes('--check')) {
		const stale = results.filter((r) => r.outcome === 'stale').length;
		console.log(`\n${chosen.length - stale} of ${chosen.length} mutants apply.`);
		process.exit(stale ? 1 : 0);
	}
	const bad = results.filter((r) => r.outcome !== 'caught');
	console.log(`\n${results.length - bad.length} of ${results.length} mutants caught by the tests named for them.`);
	if (args.includes('--markdown')) {
		console.log('\n| Goal | Planted bug | Caught by |\n| --- | --- | --- |');
		for (const r of results) {
			const named = r.m.expect.filter((e) => r.failed.includes(e));
			const more = r.failed.length - named.length;
			const by = r.outcome === 'caught' ? named.map((e) => `\`${e}\``).join(', ') + (more ? ` and ${more} more` : '') : r.outcome;
			console.log(`| ${r.m.goal} | ${r.m.bug} | ${by} |`);
		}
	}
	process.exit(bad.length ? 1 : 0);
}

if (import.meta.main) await main();
