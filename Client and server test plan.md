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
3. **No game or table ends up in a broken state.** Whatever its players do,
   and whatever happens around it, a game only reaches positions its rules
   lead to, and a table can always be played on, finished or left.
4. **The server copes with a crowd.** Many people at once, some of them up
   to no good, neither bring it down nor keep the others from playing.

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
| Every position | Whatever is played and whoever leaves, all 16 games stay in a state their rules can lead to, lose nothing when saved, and show nobody what they may not know | `server/internal/judge` |
| Simulated players | Cheats, vandals, quitters and droppers play every game while the server crashes and the database fails, and no table breaks a promise | `server/internal/sim` (and 60 s of new evenings in CI) |
| API over a real database | Outages, restarts, resent moves, friends' presence, a rush for the last seat, abusive clients | `server/internal/api` |
| The server as a process | SIGTERM and SIGKILL mid-game, requests that never arrive | `server/cmd/nightlight` |
| Live crowd | The same kinds of people, many at once and over real connections, on the real server and Postgres while both come and go | `server/internal/crowd` (and 60 s in CI), `make -C server crowd` |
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
7. **A deploy sometimes didn't tell guests their table was lost.** Found by
   the browser test, which failed 2 runs in 12. Shutdown waited for the
   tables to give each connection its last message, but not for the
   connections to send it, and the process could exit first; the guest's
   app then showed "Reconnecting…" instead of "This table has closed".
   Shutdown now waits, within its deadline, until each connection has sent
   what it was given (`TestShutdownTellsGuestsBeforeExiting`, which fails
   every time without the fix).
8. **A crash at the winning move left a game nobody could finish.** The
   move was saved, then the end of the game in a second save. A crash
   between the two brought the table back as still playing, with nobody to
   move and no clock running; the only way out was to resign, which lost
   the game the player had just won. The two are now one save
   (`TestWinningMoveSurvivesACrash`), and a table already stuck like this is
   finished when it is next opened (`TestStuckGameIsFinished`).
9. **One bug in one game took down every table.** A panic in a rules
   engine ended the server process, and guests' games with it. It now stops
   at its table: a member table is reloaded from its last save, and closed
   if it keeps happening; a guest table is closed, and the players told
   (`crash_test.go`).
10. **A deploy could hang for 20 seconds.** If a table was being loaded from
    the database as the server began to stop, shutdown waited its whole
    deadline for a table nobody had told to stop
    (`TestShutdownWhileATableLoads`).


Simulated players (see below) found the rest:

11. **Dominoes could start with a tile that doesn't exist.** When nobody was
    dealt a double, about one game for two in 350, the first player was
    told to lead "-1--1" and could only draw or pass
    (`TestNobodyHoldsADouble`).
12. **A draw offer stayed on screen for ever.** A move withdrew the offer
    without telling anyone. Both screens went on showing it, accepting it
    was refused, and nobody could offer again. Players are now told
    (`TestMoveWithdrawsTheDrawOffer`).
13. **A move that couldn't be saved withdrew the draw offer.** The move
    never happened, so the offer now stands
    (`TestUnsavedMoveKeepsTheDrawOffer`).
14. **What an outage kept from being saved stayed unsaved after it.** A
    crash later brought a finished game back as still being played. A
    table now tries again every 15 seconds until the database has
    caught up (`TestUnsavedChangesAreRetried`,
    `TestSeatsMissedAreSavedWithTheNextMove`).
15. **Joining while the database was slow locked a member out.** They were
    told the table was gone, for good, as the database hadn't heard of
    their seat. A running table is now asked first
    (`TestMemberWhoseSeatIsntStoredYet`).
16. **A refused move could come back.** If the database stored a move but
    its answer was lost, the move was refused, yet a crash brought it
    back. The game is now stored again without it
    (`TestRefusedMoveIsForgotten`).
17. **A crash split a rematch in two.** The rematch table wasn't saved with
    the game, so asking again after a crash opened another
    (`TestRematchSurvivesARestart`). A rematch that can't be opened now
    also says so, rather than "something went wrong".
18. **A rematch could wait for a deleted account.** Its seat was taken but
    nobody could ever press Ready. It is now left open, and the others see
    at once that the player has gone (`TestRemoveMemberAfterTheEnd`).
19. **A live game nobody came back to after a restart was stored for
    ever.** It now expires a day after its last save
    (`TestLiveGamesExpire`).
20. **An account could be deleted while still at a table.** A table that
    couldn't be read just then was skipped, and could never be saved
    again. Deleting the account now fails, to be tried again
    (`TestRemoveMemberFromATableThatWontLoad`). The same could happen when
    the seat was taken during an outage, or couldn't be cleared
    (`TestSeatTheStoreMissed`, `TestRemoveMemberThatCantBeSaved`).
21. **A game's play could be lost.** It was counted by a separate write
    after the end was saved. A crash between the two lost it, and so did a
    database outage as the game ended, as the write was never tried again.
    If the outage outlasted the finished table, the game was even left
    stored as still being played. The play is now counted in the same
    transaction as the end, and a finished table waits for up to a day to
    be saved (`TestPlaysCountExactlyOnce`, `TestPlayCounts`).

The live crowd (see below) found what only shows on the real server:

22. **A rush of sign-ins killed the server.** Checking a password takes
    19 MB for a moment, on purpose, and nothing limited how many were
    checked at once. With 90 people signing in together, a machine like
    production's ran out of its 1 GB, and every game stopped with it; with
    30, everyone's moves took up to 3 seconds. Passwords now take turns, as
    many at once as there are processors. Someone who has waited 10 seconds
    is told that it is busy (`TestPasswordsTakeTurns`, `TestPasswordsWait`).
23. **A request that broke off halfway was waited for, for ever.** Its
    connection stayed open, and each deploy took its full 20 seconds and
    ended as a failure. A request now has 10 seconds to arrive
    (`TestRequestsThatNeverArrive`).
24. **Whoever connected as a table closed was refused,** as if their pass
    had run out. If it was going to sleep and the database was away, they
    were refused for good. They now hear that the table is gone, or try
    again (`TestTableGoesAsSomeoneConnects`).
25. **On a busy machine Stockfish never got to play.** It was stopped if it
    hadn't started in 3 seconds, and started again a minute later. It now
    starts in its own time, and the built-in bot plays meanwhile
    (`TestSlowStart`).
26. **A zero byte in a link or a form was "something went wrong on our
    side".** It is now a bad request (`TestTextTheDatabaseCannotHold`).
27. **The log cried wolf.** Someone closing the app at the wrong moment, or
    connecting as the server stopped, was logged as an error
    (`TestLeavingIsNoError`, `TestConnectingAsTheServerStops`).

## Known behaviour, left as it is

- **A rematch keeps a seat for everyone.** Someone who has left for good
  still has one, and isn't ready. The host can remove them
  (`TestRematchWithoutSomeone`); it doesn't happen by itself. A player who
  was removed can join again with the link.
- **A sleeping slow game settles overdue moves when someone looks at it.**
  Nothing wakes it at the deadline itself, so nobody's play is counted
  until one of the players opens the game or their list of games.
- **In Mahjong, a pause after a discard still says that someone could claim
  it,** though not who. Play goes straight on when nobody can. Hiding that
  too would mean pausing after every discard.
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

## Simulated players

`server/internal/sim` plays evenings: a few people, one game, perhaps a
rematch, on the real tables and WebSocket code. Each person has a habit.
Regulars just play; droppers lose their connection; quitters resign, leave
or delete their account; stallers run down the clock; cheaters try moves
they weren't offered, old ones and other people's; vandals send garbage,
flood the table or stop reading; socialisers offer draws and rematches. On
every other evening the server also restarts and crashes, and the database
goes away, slows down or loses an answer.

`server/internal/judge` watches. It knows nothing of what anyone is up to,
only what is always promised:

- **Of every position:** the game's own check passes (`Check` in each
  game's `check.go`: the deck is whole, the chips add up, the score follows
  from the hands), somebody can move unless the game is over, saving and
  loading changes nothing, and dealing the hidden cards again changes
  nothing a player sees, nor whom they are told is to move.
- **Of every message:** each request gets one answer, only moves on offer
  are played, versions never go back, everyone is told the same story, the
  result never changes, and a move once acked survives any crash. While a
  game keeps secret who is to move, as Mahjong does when a discard may be
  claimed, nobody is told of a turn, limit, clock or move but their own.
- **Of the database:** it holds what players were told, every game that
  ended counts once for each member, and nothing is left in it for ever.

It runs in simulated time (`testing/synctest`), so an evening takes well
under a tenth of a second, and a seed gives the same evening each time (all
but about one in 600, where a timer and a message fall on the same instant
and Go picks one; play those a few times). A failure prints the story so
far and the command to play it again:

```bash
cd server
go test ./internal/sim -sim.game chess -sim.seed 20071    # one evening again
go test ./internal/sim -sim.for 5m -sim.from 500000       # look for new trouble
go test ./internal/judge -run EveryPosition -hunt 1m      # positions only, a minute a game
```

A failure is a bug in the server or a wrong idea in the simulation: decide
which before changing either. For a bug, add a test of its own next to the
code, then a planted bug to `scripts/mutants.ts`. A new game needs a
`Check` method, and `Reshuffle` if it hides anything;
`TestSecretsAreDeclared` lists the games that do.

What it doesn't cover: the browser app, the API's other endpoints, real
Postgres, many tables at once, and how much load the server can take. All
but the first are for the live crowd.

## Live crowd

`server/internal/crowd` starts the real server as a process, on a database
of its own in the local Postgres, and has a crowd come and play: members
who sign up, make friends and invite each other, and guests with a link,
a few to a table, all at once and over real connections. They have the same
habits as the simulated players, and some keep throwing broken requests at
the server, or start one and never finish it.

Meanwhile, with `-faults`, the server is killed or deployed again, the
database goes away or slows down, and people with bad connections (one in
five) lose them. The same judge watches every table. The crowd itself
checks the rest: every request is answered and none with a server error,
nobody is refused who shouldn't be, friends and invites arrive, bots play,
what was saved is what players saw, games are counted once, the server logs
no errors, stops in time, and lets go of every connection.

```bash
cd server
make crowd                                               # 100 people for a minute
make crowd CROWD="-people 1000 -members 30 -think 3s"    # more of them
make crowd CROWD="-people 100 -members 100 -rush 90"     # 90 sign in at once
go run ./cmd/crowd -h                                    # everything else
```

It prints how long everything took and, for each problem, what happened at
the table before it. Unlike a simulated evening, a run can't be played
again exactly. If a problem belongs to the tables, look for it with
`internal/sim`, which can. Whatever went wrong while the server or its
database was away is put down to that, so a rule that must hold even then
needs a check of its own.

It takes no address, and refuses a database on another machine: it can't
be let loose on production.

### How much the server can take

Measured with the server, Postgres and Stockfish sharing 960 MB, first with
one whole processor and then with a sixteenth of one. That is what Fly
[guarantees a `shared-cpu-1x`](https://fly.io/docs/machines/cpu-performance/)
once it has used up the time it saved while quiet. People took 3 seconds
over a move on average, much less than real ones do.

| Processor | People | Tables | Moves answered (95% within) | Memory, all together |
| --- | --- | --- | --- | --- |
| One | 300 | 118 | 3 ms | 392 MB |
| One | 1,000 | 407 | 12 ms | 476 MB |
| One | 2,500 | 1,012 | 165 ms | 671 MB |
| A sixteenth | 60 | 25 | 155 ms | 184 MB |
| A sixteenth | 200 | 81 | 248 ms | 283 MB |

At a sixteenth of a processor signing up takes about 4 seconds, and opening
a table up to 4 with 200 people. If 50 members then sign in at once, some
are told to try again, all are in within half a minute, and moves take 2 to
3 seconds meanwhile. A crash or a deploy with 1,000 people playing loses
no member's game (guests' tables go, as ever, and a deploy tells them so),
and 95% are back within 6 seconds.

These are from one development machine, so take them as orders of
magnitude. Fly's processors, disk and network may well be slower.

## How to run them

```bash
make -C server db-up
make -C server test
make -C server crowd
cd server && go test ./internal/game/catalogue -run '^$' -fuzz FuzzApply -fuzztime 60s
cd client && bun run test:unit --run
cd client && bun run test:server-e2e
```

- `make test` runs everything on the server with the race detector against
  Postgres. Without `NIGHTLIGHT_TEST_DATABASE_URL`, the database tests
  skip, except in CI (`CI` set), where they fail: a skipped test would
  pass there without testing anything. `-short` skips the process test.
- `test:server-e2e` builds the app and the server, then each Playwright
  worker runs its own server on a free port. The database is
  `NIGHTLIGHT_E2E_DATABASE_URL`, by default the one `make db-up` starts.
  Each run signs up new members with new handles, so runs don't collide.
- The plain `bunx playwright test` still runs only the tests that need no
  server.

## CI

- **Server** (`server.yml`): `make test` now includes all of the above on
  the server side. A new step fuzzes for 60 seconds and keeps any failing
  input as an artifact. Another plays 60 seconds of new simulated evenings,
  and a third lets a live crowd loose for 60 seconds, keeping the server's
  log if it fails. Timeout raised to 25 minutes.
- **Client** (`client.yml`): unchanged. Its unit and component run picks up
  the connection tests and the board guard.
- **Play** (`play.yml`, new): Postgres, Go, Bun and Chromium, then
  `bun run test:server-e2e`. It runs when `client/**` or `server/**`
  changes, and keeps the HTML report, with each failing test's server log,
  when it fails. It also checks that every planted bug (below) still
  applies to the code.
- **Planted bugs** (`mutants.yml`, new): the full run of
  `scripts/mutants.ts`, in four parts side by side. It runs on pull
  requests that change the list, every Monday, and by hand from the
  Actions tab.

## How we know the tests check the right thing

A test that passes proves little on its own: it may not run, or may not
look at what matters. Two checks back these tests up.

**They run.** In CI a database test that can't reach its database fails
instead of skipping (`storetest`). The logs of each run show the rest:
all browser tests and all client tests pass by name, and the
server's database, process and Stockfish packages take the seconds that
running, not skipping, takes.

**They catch the bugs they are for.** `scripts/mutants.ts` plants known
bugs in a copy of the code, one at a time, runs the tests meant to catch
each, and puts the code back. A bug counts as caught only if the tests fail and
every test named for it is among the failures; a failure to build, or a
failure somewhere else, doesn't count. Each bug is one a real change
could make, chosen for each goal:

| Goal | Planted bug | Caught by |
| --- | --- | --- |
| No illegal move is allowed | A player can move when it is not their turn: the table plays the move for whoever is to move | `TestEveryGameRefusesMovesItDidNotOffer` and 3 more |
| No illegal move is allowed | A move made against an older position is applied to the current one | `TestMoveResentOnANewConnection` and 4 more |
| No illegal move is allowed | Four in a Row takes "03" or "+3" for column 3, moves it never offered | `TestOnlyLegalMovesArePlayed` and 3 more |
| No illegal move is allowed | A refused move (a full column) still passes the turn | `TestOnlyLegalMovesArePlayed` |
| No illegal move is allowed | Four in a Row offers a full column, a move it then refuses | `TestOnlyLegalMovesArePlayed` and 1 more |
| No illegal move is allowed | Four in a Row offers moves to the player who is waiting | `TestOnlyLegalMovesArePlayed` and 4 more |
| No illegal move is allowed | Go takes "D04" or "D+4" for D4, moves it never offered | `TestOnlyLegalMovesArePlayed` and 1 more |
| No illegal move is allowed | Poker takes a raise of any amount, even a negative one | `TestOnlyLegalMovesArePlayed` and 3 more |
| No illegal move is allowed | Chess offers, and so takes, moves that leave your own king in check | `TestPerft` and 8 more |
| No illegal move is allowed | The Four in a Row board lets you press a full column the server never offered | “drops a disc in a column that has room” |
| No illegal move is allowed | The chess board sends a move to any square you press after picking a piece | “sends nothing for a square the piece can’t reach” |
| No illegal move is allowed | The Four in a Row board lets you press a full column (in the browser, against the real server) | “guests play to the end, and the board only offers moves the server allows” |
| Connections dropping | A move sent again after a reconnect, because its ack was lost, is played twice | `TestMoveIDs`, `TestMoveResentOnANewConnection`, `TestMoveResentAfterRestart` and 2 more |
| Connections dropping | A player whose connection drops loses their seat after 5 seconds instead of a minute | `TestLeaverForfeits`, `TestDroppedPlayerReturnsAfterRestart` and 3 more |
| Connections dropping | A client that stops reading holds the whole table up instead of being cut off | `TestSlowClientIsDropped` |
| Connections dropping | The app shows "Reconnecting…" after a drop but never tries again | “reconnects after a drop, waiting longer each time up to 30 seconds” |
| Connections dropping | The app never reconnects after a drop (in the browser, against the real server) | “a dropped connection and a reload lose nothing” |
| Connections dropping | The app waits longer and longer between tries with no cap, minutes or hours | “reconnects after a drop, waiting longer each time up to 30 seconds” |
| Connections dropping | After one long outage, every later drop waits the longest time | “reconnects after a drop, waiting longer each time up to 30 seconds” |
| Connections dropping | On a dead network the app waits for the browser to notice, which can take minutes | “pings, and treats a connection that stops answering as dropped” |
| Connections dropping | When the network or the tab comes back, the app waits out its backoff instead of trying at once | “reconnects at once when the network or the tab comes back” |
| Connections dropping | A move sent just before a drop is never answered: the button spins for ever | “fails waiting requests when the connection drops, and refuses new ones until it is back” |
| Connections dropping | Two tabs open on one table take it back from each other for ever | “does not fight another tab for the table, but can take it back” |
| Connections dropping | An app whose pass has run out keeps reconnecting for ever instead of saying so | “stops for good when the server refuses the hello” |
| Connections dropping | Players lose a seat whose minute ran out while nobody was at the table, such as across a restart | `TestBothBackAfterEveryoneAway` and 1 more |
| Friends dropping | Friends keep seeing you online and at your table after your connection drops | `TestFriendsSeeATableConnectionComeAndGo`, `TestPresenceFollowsConnections` |
| Database connectivity | While the database is down, reconnecting players are told their session has ended, and their app gives up | `TestLiveThroughDatabaseOutage` |
| Database connectivity | A connection refused because the database is down is closed as unauthorized, so the app gives up | `TestLiveThroughDatabaseOutage` |
| Database connectivity | A move that could not be saved is announced anyway, and lost if the server then restarts | `TestUnsavedMoveIsRefused`, `TestWinningMoveThatCantBeSaved`, `TestLiveThroughDatabaseOutage` and 1 more |
| Database connectivity | A saved table that can't be loaded while the database is down is reported as gone for good | `TestDatabaseDownWhileLoading` |
| Database connectivity | A slow game goes to sleep even though it couldn't be saved, and is lost | `TestSlowGameStaysAwakeWhileDatabaseDown` |
| Database connectivity | Guests' games, which are never stored, stop when the database is down | `TestGuestGamesCarryOnWhileDatabaseDown`, `TestLiveThroughDatabaseOutage` and 1 more |
| Database connectivity | Seats that could not be saved are left out of the next save, so the database doesn't know who is playing | `TestUnsavedChangesAreRetried`, `TestSeatsMissedAreSavedWithTheNextMove` |
| Database connectivity | A member who joined while the database was too slow to store it is told the table is gone, for good | `TestMemberWhoseSeatIsntStoredYet` |
| Database connectivity | An account is deleted though one of its tables couldn't be read, and that table can never be saved again | `TestRemoveMemberFromATableThatWontLoad` |
| Database connectivity | A member who joined during an outage can't find the game, and can delete their account while still at the table | `TestSeatTheStoreMissed` |
| Database connectivity | An account is deleted though the database still seats it, so after a crash the table names someone who does not exist | `TestRemoveMemberThatCantBeSaved` |
| Database connectivity | A finished table closes on time during an outage, so its end is never stored and its plays never count | `TestPlaysCountExactlyOnce` |
| Server restarts and crashes | A deploy ends members' games instead of saving them | `TestLiveAcrossRestart`, `TestServerRestartsAndCrashes`, `TestMemberGamesSurviveRestart` and 13 more |
| Server restarts and crashes | A deploy ends members' games (in the browser, against the real server) | “members play on through a deploy and a crash” |
| Server restarts and crashes | Guests whose table a restart loses aren't told, and their app reconnects to nothing | `TestLiveAcrossRestart`, `TestServerRestartsAndCrashes` and 2 more |
| Server restarts and crashes | Guests aren't told a restart lost their table (in the browser, against the real server) | “guests are told when a restart loses their table” |
| Server restarts and crashes | The server exits before it has told guests a restart lost their table, so their app reconnects to nothing | `TestShutdownTellsGuestsBeforeExiting` |
| Server restarts and crashes | A restart gives a player back the time they had spent thinking on their move | `TestClockAcrossRestart`, `TestClockRunsOutAcrossRestart` |
| Server restarts and crashes | A move saved just before a crash is played again when the app resends it | `TestMoveResentAfterRestart`, `TestServerRestartsAndCrashes` |
| Server restarts and crashes | Every restart counts a finished game's plays again | `TestPlayCounts`, `TestServerRestartsAndCrashes` |
| Server restarts and crashes | A winning move that was stored but refused, as the database's answer was lost, counts a play, and counts again when it is made again | `TestPlayCounts` |
| Server restarts and crashes | After a restart, players who never come back are never timed out, and the game waits for ever | `TestMemberGamesSurviveRestart` |
| Server restarts and crashes | The winning move is saved before the end of the game, so a crash between the two saves leaves a game nobody can finish | `TestWinningMoveSurvivesACrash` |
| Server restarts and crashes | A game stored as still playing though it is over stays that way, with nobody to move | `TestStuckGameIsFinished` |
| Server restarts and crashes | A bug in a game's rules ends a members' game instead of going back to its last save | `TestMemberGameSurvivesAPanic`, `TestTableThatKeepsPanickingIsClosed` |
| Server restarts and crashes | A table whose saved game always crashes is reloaded for ever | `TestTableThatKeepsPanickingIsClosed` |
| Server restarts and crashes | A deploy waits its full 20 seconds for a table that was still loading | `TestShutdownWhileATableLoads` |
| Server restarts and crashes | The app keeps reconnecting to a table the server said has closed | “stops for good when the table closes, and says why” |
| Other edge cases | Joining a full table takes someone's seat | `TestOnlyOneJoinGetsTheLastSeat` and 3 more |
| Other edge cases | Any player in the waiting room can throw another one out | `TestHostRemovesAPlayer`, `TestRemovedGuestHasNoSeat` |
| Other edge cases | The host removes whoever has the seat by now, not the player they saw there | `TestHostRemovesAPlayer` |
| Other edge cases | A slow game waits for ever for someone who quit | `TestSlowGameTimeLimit`, `TestSlowGameGoesOnWithoutALatePlayer` |
| Other edge cases | Each time a sleeping slow game is looked at, the player it waits for gets three more days | `TestSlowGameTimeLimit` |
| Other edge cases | A slow game against bots ends if the player is away for three days | `TestNobodyWaitingNoLimit` |
| Other edge cases | Everyone at a Mahjong table is told which players could claim a discard | `TestHiddenTurns` |
| Other edge cases | Once a player passes on a discard, the others are told who it was | `TestHiddenTurns` |
| Other edge cases | Mahjong doesn't say that claims are secret | `TestClaimsAreSecret`, `TestEveryPositionHolds` |
| No table or game in a broken state | After a crash, asking for a rematch again opens a second one, and the players end up at different tables | `TestEvenings` |
| No table or game in a broken state | What could not be saved during an outage stays unsaved after it, so a crash later brings a finished game back | `TestEvenings` |
| No table or game in a broken state | A move refused because the database's answer was lost stays stored, and a crash brings it back | `TestEvenings` |
| No table or game in a broken state | A move withdraws a draw offer without telling anyone: both screens go on showing it, and nobody can answer it or offer again | `TestEvenings` |
| No table or game in a broken state | A move that could not be saved, and so never happened, withdraws the draw offer all the same | `TestEvenings` |
| No table or game in a broken state | A rematch keeps a seat for someone who deleted their account, and can never start | `TestEvenings` |
| No table or game in a broken state | A live game that nobody comes back to after a restart is stored for ever | `TestEvenings` |
| No table or game in a broken state | A player whose connection drops for half a minute loses their seat | `TestEvenings` |
| No table or game in a broken state | Crazy Eights loses a card each time the discards become the stock | `TestEvenings` |
| No table or game in a broken state | Crazy Eights sends a player the other's hand when only two are playing | `TestEvenings` |
| No table or game in a broken state | When nobody is dealt a double, the first player must lead a tile that does not exist | `TestNobodyHoldsADouble` |
| Connections dropping | Someone who connects just as the table closes is refused, as if their pass had run out | `TestTableGoesAsSomeoneConnects` |
| Many people at once, on the real server | When many people sign in at once, the server runs out of memory and is killed, with every game on it | `TestPasswordsTakeTurns` |
| Many people at once, on the real server | A request that breaks off halfway holds its connection for ever, and each deploy up until its deadline | `TestRequestsThatNeverArrive` |
| Many people at once, on the real server | On a busy machine Stockfish is stopped before it has started, every minute, and never plays | `TestSlowStart` |
| Many people at once, on the real server | A zero byte in a link or a form is reported as "something went wrong on our side", and logged as an error | `TestTextTheDatabaseCannotHold` |
| Many people at once, on the real server | Moves are acked without being saved, and a crash takes them back | `TestCrowd` |
| Many people at once, on the real server | Connections to tables are never closed at the server's end, until it runs out of them | `TestCrowd` |

All 81 were caught when last run: the last 7 with this change, the other 74
before it.

Running the bugs found weak spots, all fixed:

- **The legality test missed a game offering a full column.** It played
  two short random games of Four in a Row and tried 3 of the offered
  moves at each step, so a full column, rare in random play, was offered
  and never tried. Only Four in a Row's own tests caught it. Now every
  offered move is tried (up to 24 a seat) and short games are played
  again until the step budget is used, which costs about 3 seconds.
- **No board test pressed a square a piece can't reach,** so a chess
  board that sent a move there passed. A test does now.
- **The deploy race above** (finding 7) showed up as a flaky browser test
  while the bugs were being run.
- **A table that saves again without a pause hung the simulator** instead of
  failing it: simulated time never moved on. Its database now fails a
  server that asks a thousand things at one instant.
- **The simulator catches rare bugs only by playing a lot.** Seats left out
  of the save after an outage matter only if the outage lasts from the join
  until after the start. It found nothing in 640 evenings, and 10 cases in
  a minute of stormy ones, so that bug is planted for the table's own tests.
- **A minute of evenings was a minute of four games.** Go runs only as many
  games at once as there are processors, and by the others' turn the time
  was up, so they passed without playing. Each game now has its share of
  the time, and one that plays nothing fails.

What the bugs can't show:

- **The rules themselves.** The legality tests prove the server takes
  only what it offers. Whether it offers the right moves, such as no
  moving into check, is up to each game's own rule tests (Chess's move
  counts caught that one; the legality test can't).
- **Rare positions.** Random play reaches common positions. Each game's
  own tests cover the rare ones it knows of.
- **Bugs nobody thought of.** The bugs are a sample, picked for the goals.
  When a test is added for a new kind of failure, add a bug it should
  catch.

Run it with Go, Bun and the test database (about half an hour):

```bash
bun scripts/mutants.ts
```

`bun scripts/mutants.ts restart` runs only the bugs whose id contains
"restart", and `--check` says whether every bug still applies. When the
code moves under one, it is reported as stale: point it at the new code.

The bugs go into a copy of the repository in a temporary folder, made
from the files as they are, uncommitted changes included, and removed
when the run ends. Your own copy is never changed, so it is safe to run
other tests at the same time, or to stop a run however you like.

## Still to do

### A crowd on Fly itself

The live crowd runs on a development machine, held to production's limits.
Only Fly's own processors, disk and proxy can say what production takes. It
would need a second app there, for the length of a test, and a crowd that
can be pointed at that app and nothing else. After that, a few players in
real browsers, and some who are told to look for ways to cheat, would cover
the app as well.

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
- **False alarms from the simulated players.** CI plays new evenings on
  every run, so a rare mistake in the simulation can fail a run that
  changed nothing. The last long hunts met about one in 30,000 evenings;
  CI plays about 5,000. Replay the seed and fix whichever is wrong.
- **CI time.** The server job takes a few minutes for the tests, plus
  the minute of fuzzing. The Play job takes under a minute of tests after
  its builds. If the bot-driven games make it slow, run all games on `main`
  and only Eights and Chess on pull requests.
- **Shared e2e database.** The browser tests share one database across
  workers and runs. They use new handles each time and never depend on what
  is already there; keep it that way.
