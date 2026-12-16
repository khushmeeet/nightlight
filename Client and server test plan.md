# Client and server test plan

## Goals

1. **No illegal move is ever played.** The server is the referee: every
   game must refuse any move it didn't offer, however it is spelled, from
   whoever sends it, at any point, and leave the game untouched when it
   does. The client should never offer or send such a move in the first
   place.
2. **Games survive what goes wrong around them.** Connections drop, players
   and friends leave and come back, the database goes away, and the server
   is deployed or crashes mid-game. A game that can be kept is kept, and
   every player is told the truth about where it stands.

## Review of the first version of this plan

The first version asked a narrower question: do the client and server agree
on move formats? Its three steps (an allowed-move guard in the board tests,
server-made snapshots, real games in the browser) are sound and ordered
cheapest first. But measured against the goals above, it had gaps:

- **It tested the client's side of illegal moves only.** Nothing checked
  that the server refuses what it didn't offer. That is where the guarantee
  has to hold, because anyone can send anything down the socket. The new
  tests found two games taking moves they never offered.
- **It had no failure cases.** Dropped connections, players and friends
  dropping, database outages and restarts appeared only as "reload
  mid-game, later".
- **Step 3's setup couldn't test restarts.** With the server as a Playwright
  `webServer` in dev mode, tests can't stop or kill it, and dev mode makes
  a new secret on every start, so guest passes wouldn't survive a restart
  anyway. The tests now run the server themselves, with a fixed secret, and
  the Go server serves the built app as it does in production.
- **The step 1 guard had one hole.** Landlord's trade offers
  (`offer:<to>:…`) are typed out and are never in the legal list. The server
  checks them separately, so the guard has to let them through.

The plan is now arranged by goal. Step 1 and the restart and reconnect
parts of step 3 are done. Step 2 and step 3's bot-driven games for every
game are still to do (see the end).

## What is tested now

| Layer | What it proves | Where |
| --- | --- | --- |
| Engine legality | All 16 games refuse every move they didn't offer, and stay unchanged | `server/internal/game/catalogue` |
| Fuzzing | The same, for made-up positions and moves | `server/internal/game/catalogue` (60 s in CI) |
| Table runtime | The table refuses illegal, out-of-turn, stale and wrong-phase moves in every game, and plays on or ends correctly when a player leaves | `server/internal/table` |
| Table edges | Clocks, saves and restarts, slow clients, failed saves, database down | `server/internal/table` |
| API over a real database | Outages, restarts, resent moves, friends' presence, a rush for the last seat, abusive clients | `server/internal/api` |
| The server as a process | SIGTERM and SIGKILL mid-game | `server/cmd/nightlight` |
| Client connection | Reconnecting, backoff, dead networks, refusals | `client/src/lib/live.svelte.spec.ts` |
| Board guard | No board test may send a move it wasn't offered | every `client/src/lib/games/*.svelte.spec.ts` |
| Browser against the server | Whole games, drops, reloads, deploys and crashes, through the UI | `client/e2e/play.server.e2e.ts` |

### Goal 1: illegal moves

- **`legality_test.go`, `TestOnlyLegalMovesArePlayed`**: plays every game
  at its fewest and most players with random legal moves and bot moves,
  saving and reloading along the way. At each turn it checks:
  - a seat not to move is offered nothing;
  - no move is offered twice;
  - sampled legal moves do apply;
  - every other candidate is refused with `ErrIllegal` and leaves the game
    exactly as it was (its JSON, whose move it is, the result, and every
    seat's legal moves and view).

  The candidates are other seats' moves, moves seen earlier in the game,
  garbage, and near-misses of legal moves. Near-misses change case, add
  spaces, add or drop characters, swap parts, put a `0`, `+` or `-` before
  numbers, and nudge numbers by 1 or 100.
- **`TestLandlordOffersAreChecked`**: Landlord's free-form trade offers.
  Offers to yourself or to a bankrupt player, of cash or property someone
  doesn't have, malformed fields, duplicate squares and overflows are all
  refused, and good offers are accepted only when an offer may be made.
- **`fuzz_test.go`, `FuzzApply`**: any game, player count, seed, number of
  moves played and move string. A legal move must apply; anything else must
  be refused with the game unchanged; nothing may panic.
- **`everygame_test.go`, `TestEveryGameRefusesMovesItDidNotOffer`**: the
  same idea through the table and its protocol, for all 16 games. Each
  illegal move gets exactly one `illegal` reject with its ref, and nobody
  else hears of it. Moves out of turn get `not_your_turn`.
- **`resilience_test.go`, `TestLiveRefusesMisbehaviour`**: a first message
  that isn't hello, bad JSON, unknown types, moves in the lobby, and an
  oversized message (which closes the connection).
- **Board guard**: `renderBoard` in `client/src/lib/games/testFrame.ts`
  fails any board test whose board sends a move that isn't in its table's
  `legal` (Landlord offers aside). In development, `GameTable.svelte` logs
  `Move not offered by the server` for the same thing.
- **Browser**: in a real game, the columns a player can press are exactly
  the moves the server offers. Nothing is pressable on the other player's
  turn, and a full column is never offered.

### Goal 2: what goes wrong around a game

- **Connections drop.** These tests cover drops and the grace period for
  each game: the table tests, the API's `TestMoveResentOnANewConnection`
  (the other player sees the seat held for a minute, and the resent move is
  acked, not played twice) and `TestSlowClientIsDropped`. On the client,
  `live.svelte.spec.ts` covers backoff (1, 2, 4… 30 s, spread out), waking
  when the network or tab comes back, a connection that stops answering
  pings, and requests failing and being refused while offline. In the
  browser, a cut socket shows "Reconnecting…" and play goes on, and so does
  a reload.
- **Players and friends drop.** `TestEveryGameSurvivesALeaver` covers all
  16 games. Games that can go on without a player do, and never ask them to
  move again; the others end with the leaver (and a Spades partner) losing.
  `TestFriendsSeeATableConnectionComeAndGo` covers friends: when a friend's
  table connection drops, the others' apps are told, and they see them
  offline, last seen just now. When it comes back they see them online and
  playing, and at which table if they share it.
- **The database goes away.** `storetest` can now take a test's database
  away and bring it back (`DB.Down`, `DB.Up`).
  - `TestLiveThroughDatabaseOutage`: health reports the outage. A member's
    move can't be saved, so it is refused (`save_failed`) and nobody hears
    of it. Guest games carry on. A member reconnecting is asked to try
    again, not told their session ended. Once the database is back, the move
    goes through once and the play is counted once.
  - At the table level: failed saves at a winning move and at shutdown, and
    loading while the database is down.
- **The server restarts.** `TestLiveAcrossRestart` runs member, mixed and
  guest tables through two restarts.
  `TestServerRestartsAndCrashes` runs the real binary, SIGTERMed and
  SIGKILLed mid-game, including a kill as a move arrives and one after it
  was saved but before its ack. Members' games come back at the last acked
  move, guest-only tables are closed as "restarting", and plays are counted
  once. In the table tests, clocks are charged correctly across restarts.
  In the browser, members play on through a deploy and a crash, and guests
  are told their table was lost.
- **Several people at once.** `TestOnlyOneJoinGetsTheLastSeat`: eight
  members and guests ask for the last seat together, and exactly one gets
  it.

## What the tests found, and what was fixed

1. **Go took moves it never offered.** `D04` and `D+4` were read as `D4`.
   `goban.Point` now accepts only a point's own name.
2. **Four in a Row took `03`, `+3` and ` 3` as column 3.** It now accepts
   only the column's own number.
3. **A restart forgave time on the clock.** Time spent on the current move
   before a restart was never charged. Shutdown now charges the running
   clocks before saving; the time the server is down is charged to nobody.
4. **A database outage locked members out of their table for good.** A
   member reconnecting while the database was unreachable was told "Your
   session has ended", and the app stops reconnecting after that. Only a
   token that belongs to no one gets that answer now (`table.ErrUnauthorized`).
   Anything else closes with "try again later" (1013), and the app keeps
   trying.
5. **A move resent after a crash was called stale.** A move's id reached the
   database only with the next save, so after a crash the app's resend was
   refused as stale rather than acked. The id is now saved with its move.
6. **A dead network looked connected.** When pings went unanswered, the app
   closed the socket and waited for the browser to report it closed, which
   on a dead network can take a minute or more, all the while showing the
   table as connected. It now drops the connection at once and reconnects.

## Known behaviour, left as it is

- **No new tables while the database is down, guest ones included.** A new
  table's name is checked against the database. Tables already running
  carry on.
- **Friends miss changes made during an outage.** A friend who comes or
  goes while the database is down isn't announced (the friend list can't be
  read), and nothing announces it later.
- **The app never resends a move.** A move in flight when the connection
  drops is reported as failed, even if it was played; the state after
  reconnecting shows what happened. The server would ack a resent move id,
  so the app could resend unacked moves if this ever matters.
- **A page loaded during an outage shows a member as signed out** until the
  next load: `/api/me` fails, and the app starts as a guest.

## How to run them

```bash
make -C server db-up
make -C server test
cd server && go test ./internal/game/catalogue -run '^$' -fuzz FuzzApply -fuzztime 60s
cd client && bun run test:unit --run
cd client && bun run test:server-e2e
```

- `make test` runs everything on the server with the race detector against
  Postgres. Without `NIGHTLIGHT_TEST_DATABASE_URL`, the database tests
  skip, and `-short` skips the process test.
- `test:server-e2e` builds the app and the server, then each Playwright
  worker runs its own server on a free port. The database is
  `NIGHTLIGHT_E2E_DATABASE_URL`, by default the one `make db-up` starts.
  Each run signs up new members with new handles, so runs don't collide.
- The plain `bunx playwright test` still runs only the tests that need no
  server.

## CI

- **Server** (`server.yml`): `make test` now includes all of the above on
  the server side. A new step fuzzes for 60 seconds and keeps any failing
  input as an artifact. Timeout raised to 20 minutes.
- **Client** (`client.yml`): unchanged. Its unit and component run picks up
  the connection tests and the board guard.
- **Play** (`play.yml`, new): Postgres, Go, Bun and Chromium, then
  `bun run test:server-e2e`. It runs when `client/**` or `server/**`
  changes, and keeps the HTML report, with each failing test's server log,
  when it fails.

## Still to do

### Server-made snapshots (the first plan's step 2)

The client's board tests still use positions written by hand. The engines
should write real ones, so a change on either side that the other doesn't
expect fails a test.

1. Add `server/internal/game/fixtures_test.go`. It plays a few seeded games
   per game with bot moves, and records what each seat to move would be
   sent (`{ seat, view, toMove, legal }`), choosing turns that reach the
   cases that matter:
   - **Eights:** an eight in hand, an eight on top, a forced draw, an empty
     stock, the special cards.
   - **Hearts:** passing, leading, following suit, hearts unbroken, the
     queen.
   - **Chess:** castling, en passant, promotion, check, Black to move.
   - **Checkers:** forced and multiple captures, two routes to one square,
     kings.
   - **Four in a Row:** a full column.
   - **Yacht:** each roll, kept dice, a nearly full card.
2. Write them to `client/src/lib/games/fixtures/<game>.json`: golden files
   rewritten with `-update`. Without the flag, a difference fails the test
   and names the command to run. Add the fixtures to the Server workflow's
   `paths`.
3. Add one `<Game>.contract.svelte.spec.ts` per game. It renders each
   snapshot and checks three things: that what the board enables is
   exactly what some legal move starts from; that every legal move can be
   made by clicking and sends exactly that string; and that the view
   renders.

**Done when:** writing `8C/H` for `8C:H` in `eights.go` (and running
`-update`) fails the Eights contract test, and so does the client sending
`8C-H`.

### Whole games for every game in the browser (the rest of step 3)

The browser tests play Four in a Row. Extend them to Eights and Chess first,
then Hearts, Checkers and Yacht. Each test plays a table with bots in the
other seats, no clock, and a simple seeded player that presses whatever is
offered and answers any picker. It fails on any rejection, on a turn where
nothing can be pressed, on a console error (including the guard's
`Move not offered by the server`), or on passing a move limit. At the end,
press Rematch once.

### More failure cases worth a test each

- The database going away during a browser game. Run it through `psql`
  in the test, or through a test-only endpoint.
- A slow game (members, days per move) put to sleep and woken by a move,
  across a restart, with its clock.
- Two tabs of one player: "Play here instead" takes the table back, and
  the other tab stops.
- Presence in the browser: the friends page showing a friend drop and come
  back.

## Risks

- **Flaky runs.** Wait on the page, never on fixed times. The tests don't
  retry, so a real failure isn't hidden. Repeat a new test (`--repeat-each`,
  `-count`) before trusting it.
- **CI time.** The server job takes a few minutes for the tests, plus
  the minute of fuzzing. The Play job takes under a minute of tests after
  its builds. If the bot-driven games make it slow, run all games on `main`
  and only Eights and Chess on pull requests.
- **Shared e2e database.** The browser tests share one database across
  workers and runs. They use new handles each time and never depend on what
  is already there; keep it that way.
