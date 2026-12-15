# Client and server test plan

The client's board tests feed each board a made-up position and a list of
allowed moves. They check the board's own logic well (breaking the code on
purpose makes the right test fail), but they can't show that the board and
the server agree: if the client misreads a move format, a test written from
the same reading passes. This plan adds three layers, cheapest first. Do
them in order; each one is useful alone.

| Step | What it catches | Size | Runs in |
| --- | --- | --- | --- |
| 1. Allowed-move guard | A board sending a move it wasn't offered | An hour or less | Existing component tests |
| 2. Server-made snapshots | Move formats and views the client misreads | About a day | Server CI and client CI, about a second |
| 3. Real games in the browser | Everything between the click and the server, including being stuck | Two to three days | A new CI job, 2–4 minutes |

## 1. Allowed-move guard

**Goal:** a test fails whenever a board sends a move that isn't in the list
it was given, the way the server would refuse it.

1. In `client/src/lib/games/testFrame.ts`, add `onmoveFor(table)`. It returns
   a `vi.fn()` that throws `Sent "<move>", which isn't one of: …` when the
   move isn't in `table.legal`.
2. Use it in every `*.svelte.spec.ts` in place of a bare `vi.fn()`. Tests
   that check a move is not sent keep asserting `not.toHaveBeenCalled()`.
3. In the app, `GameTable.svelte`'s `move()`: when `import.meta.env.DEV`
   is true and the move isn't in `st.legal`, log
   `console.error('Move not offered by the server', move, st.legal)` before
   sending. Production still just sends and shows the server's answer.

**Done when:** putting back the suit-picker bug (closing the picker before
sending) fails with the guard's message, not only the `toHaveBeenCalledWith`
check.

## 2. Server-made snapshots

**Goal:** the client tests use positions and allowed-move lists that came
from the real Go engines, and the server's CI keeps them current.

### Server side
1. Add `server/internal/game/fixtures_test.go` (package `game_test`, using
   `catalogue.Games(nil)`, so the chess bot plays its own short search and
   needs no Stockfish).
2. For each game, play a few whole games with a fixed seed
   (`rand.New(rand.NewPCG(seed, 1))`), every seat moving by the engine's
   `BotMove`. Use seeds and player counts that reach the cases that matter
   (step 4 below).
3. At each turn, for each seat in `ToMove()`, record what that seat would be
   sent, in the same shape as the socket's `state` message:
   `{ seat, view: g.View(seat), toMove, legal: g.Legal(seat) }`.
   Keep the file small: record every turn of one game, or a spread of turns
   (start, middle, special moves, end), not hundreds.
4. Make sure the snapshots include, per game:
   - **Eights:** an eight in hand (moves like `8C:H`), an eight on top, a
     forced draw, a pass with an empty stock, a two (draw two), a queen,
     an ace (reversed direction).
   - **Hearts:** the pass phase (three-card moves), a no-pass hand, leading,
     following suit, hearts not yet broken, the queen of spades.
   - **Chess:** castling, en passant, promotion (four moves to one square),
     check, Black to move.
   - **Checkers:** a forced capture, a multi-jump, two routes to the same
     square, a king.
   - **Four in a Row:** a full column.
   - **Yacht:** each roll count (0 to 3), kept dice, a full card near the end.
5. Write them to `client/src/lib/games/fixtures/<game>.json`, sorted and
   indented so diffs read well, with a header line saying they're generated.
6. Follow the usual golden-file pattern: `go test ./internal/game -run
   Fixtures -update` rewrites the files; without `-update`, the test fails
   if what it would write differs from what's committed, and the failure
   names the command to run. The server CI then catches an engine change
   that would surprise the client.
7. Add `client/src/lib/games/fixtures/**` to the Server workflow's `paths`,
   so a hand edit to a snapshot also runs the check.

### Client side
1. Add `client/src/lib/games/fixtures.ts` with helpers that load a game's
   snapshots and give back `GameState` objects (`state(view, legal, toMove)`
   from `testFrame.ts`).
2. One new spec per game, `<Game>.contract.svelte.spec.ts`, that renders the
   board with each snapshot (as the seat it was recorded for) and checks:
   - **What's offered matches:** cards the board raises, or squares, columns
     and dice it enables, are exactly the ones some allowed move starts
     from. Nothing more and nothing less.
   - **Every move can be made:** for each allowed move, drive the board to
     send it: press the card then the suit, the square then the target and
     the promotion piece, the dice then Roll, and so on. Check that the board
     sends exactly that string. One small `movesFor<Game>` function per game
     turns a move into the clicks.
   - **The view reads:** the board renders without errors, and key text
     (whose turn, the suit to follow, scores) matches the view.
3. Keep the hand-written specs; they describe behaviour, and the snapshot
   specs prove agreement with the server.

**Done when:** changing `eights.go` to write `8C/H` instead of `8C:H` (and
running `-update`) fails the Eights contract test, and so does changing the
client to send `8C-H`.

## 3. Real games in the browser

**Goal:** Playwright plays whole games in the built app against the real
server and Postgres, with bots in the other seats, and fails if the server
ever refuses a move or the player gets stuck.

### Setup
1. **No sign-up needed.** `POST /api/tables` is public: a guest can create a
   table and gets a guest token. That avoids the sign-up limit (10 an hour
   for each IP). Use a member account only for one test of the signed-in
   flow, created once per run and saved with Playwright's `storageState`.
2. New Playwright config, `client/playwright.server.config.ts`, with:
   - `testMatch: '**/*.server.e2e.ts'`;
   - two `webServer` entries: the Go server
     (`go run ./cmd/nightlight` in `server/`, with `NIGHTLIGHT_DEV=1`,
     `NIGHTLIGHT_ADDR=:8090` and the test `DATABASE_URL`), waiting on
     `/api/health`; and `vite preview` with `NIGHTLIGHT_API=http://localhost:8090`;
   - `retries: 1` in CI only, traces kept on failure.
3. Script `test:server-e2e` in `client/package.json`. Locally it needs
   Postgres from `server/compose.yaml`.
4. CI: a new job, `play`, in `client.yml`. It runs Postgres as a service
   (copy the block from `server.yml`), sets up Go and Bun, builds the client,
   installs Chromium and runs `bun run test:server-e2e`. It runs when
   `client/**` or `server/**` changes, so the paths widen for this job; put
   it in its own workflow if that's simpler. No Stockfish: without it the
   chess bot uses its own short search.

### The tests (`client/src/routes/play.server.e2e.ts`)
For each game (Eights and Chess first, then Hearts, Checkers, Four in a Row,
Yacht):
1. Create a table through the API with `fillWithBots: true`, the most players
   the game allows, no clock (`pace: "live"`, `clock` null) so the run
   never times out, and default options. Open `/t/<slug>`, then sit and ready
   up through the page as a person would.
2. Play to the end with a simple player that picks whatever is legal:
   - on your turn, press one of the raised cards, enabled squares or columns
     (picked with a seeded random, so a failure can be replayed), or Draw /
     Pass / Roll / a score box;
   - answer any picker that opens: a suit, a promotion piece, a route, the
     three cards to pass;
   - wait for the page to change (the turn moving on, or the view's version)
     rather than for fixed times.
3. Fail at once if:
   - "That move isn't allowed" or any other rejection appears;
   - it's your turn and nothing on the page can be pressed (stuck);
   - the page shows an error, or the console logs one (including step 1's
     "Move not offered by the server");
   - the game hasn't ended after a move limit (for example 400 moves, or 60
     for Four in a Row).
4. At the end, check the result banner appears, and press Rematch once to
   check a new table opens.
5. Extras worth one test each, later: reload mid-game and keep playing
   (state is restored); two browser pages as two players at one table
   (no bots); a draw offer accepted in chess.

**Done when:** putting back the suit-picker bug makes the Eights game test
fail with "That move isn't allowed", and the job passes reliably on ten
runs in a row.

## Risks and decisions for later

- **Flaky runs.** Most come from waiting on time instead of the page. Use
  Playwright's auto-waiting on the next state, and keep `retries` at 1 in CI
  so a real failure isn't hidden.
- **Random deals.** Step 3's player handles any deal, so the server needn't
  be seeded. If a failure needs replaying exactly, a test-only
  `NIGHTLIGHT_SEED` setting could fix the server's random source; leave it
  out until needed.
- **Snapshot size.** Keep each fixture file under a few hundred KB. If a game
  needs many positions, record selected turns, not all.
- **CI time.** The `play` job adds 2–4 minutes and runs in parallel with
  `check`. If it grows, run the full set on `main` and only Eights and Chess
  on pull requests.
