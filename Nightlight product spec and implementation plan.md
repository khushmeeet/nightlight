# Nightlight: product spec and implementation plan

Dec 12, 2026 · @Khushmeet Singh

# Part 1 — Product spec

## Overview

Nightlight is a web app for playing classic card, board and tile games with friends or alone, with no ads and no monetization. Anyone can start a game in two clicks and share a link; members also get friends, groups and direct invites.

**Goals**

- Start a game from the home screen without dialogs or menu-hopping.
- Play with anyone through a link, with no signup.
- Give members a simple social layer: friends, groups, invites, play counts.
- Keep very little data: guests leave nothing behind, and finished games are deleted.

**Principles**

- **Quiet, conservative design.** The app does not sell itself. It uses the bevel.css look with a few tactile touches: the leather profile panel, card-stock buttons, ticket-stub game cards.
- **The server is the referee.** All game rules run on the server; the app only draws the game and sends requests.
- **Simple to run.** One Go service and one Postgres database, sized for a single small server.

## Members and guests

There are two kinds of player: guests, who play by link and leave nothing behind, and members, who sign up with an email, a password and a handle, and sign in with either the handle or the email. Handles are unique and are how members find each other; an email may be shared by several accounts, such as a family's. Signing up always creates a fresh account; nothing carries over from guest play.

| Capability | Guest | Member |
| --- | --- | --- |
| Join a table by link | Yes, with a display name | Yes |
| Create a table and share its link | Yes | Yes |
| Invite friends or groups directly | No | Yes |
| Friends, groups, friend requests | No | Yes |
| Slow games (moves over days) | No | Yes |
| Game survives a server restart | No | Yes |
| Play counts per game | No | Yes |
| Data kept after the game | Nothing | Account, friends, groups, play counts |

A guest's identity is a short-lived token holding their display name and table. It works only for that table, and stops working after 48 hours or once the table is gone, whichever comes first.

## Game catalogue

The catalogue is 16 games: 14 that most people already know, so nobody has to learn rules before playing, plus Go and Mahjong, which the designs show. All are turn-based, so each works live or as a slow game.

| Game | Players | Kind | Notes |
| --- | --- | --- | --- |
| Chess | 2 | Board | Time controls; the host picks a side (White, Black or Random) and a bot level (Easy, Medium or Hard); threefold repetition and the fifty-move rule draw automatically; running out of time draws if the opponent could never checkmate; bots via Stockfish |
| Checkers | 2 | Board | Drawn automatically after 40 moves each without a capture or an uncrowned piece moving |
| Go | 2 | Board | 9×9, 13×13 or 19×19; Japanese counting with 6.5 komi; positional superko; after two passes both players mark dead stones and accept the count |
| Backgammon | 2 | Board, dice | Match length, doubling cube |
| Four in a Row | 2 | Board | Connect 4-style |
| Ludo | 2–4 | Board, dice |  |
| Solitaire | 1 | Cards | Klondike only; no Spider or FreeCell |
| Hearts | 4 | Cards, trick-taking | Game to 50 or 100; only a heart breaks hearts, not the queen of spades |
| Spades | 4 (two teams) | Cards, trick-taking |  |
| Eights | 2–6 | Cards, shedding | Crazy Eights with Uno-style action cards: a two makes the next player draw two, a queen skips, an ace reverses; one hand decides the game |
| Gin Rummy | 2 | Cards |  |
| Poker | 2–8 | Cards | Texas Hold'em with play chips only |
| Dominoes | 2–4 | Tiles | Draw and block variants |
| Mahjong | 4 | Tiles | Riichi rules, red fives off; East round or East and South rounds; no abortive draws or nagashi mangan |
| Yacht | 1–6 | Dice | Yahtzee-style |
| Landlord | 2–6 | Board, trading | Monopoly-style, after The Landlord's Game (1904) |

Games use generic names and original art. Uno, Monopoly, Yahtzee and Connect 4 are trademarks, so those names and their looks are never used.

## Screens and key flows

Five screens are designed in the Round 3 storyboard; seven more are needed before launch.

| Screen | Purpose | Design |
| --- | --- | --- |
| Intro | Illustration, one paragraph, "Go to the games" | Done |
| Home | Profile panel, Your games, game grid with Play now and Invite | Done (member and guest views) |
| Invite dialog | Table setup, invite friends and groups, then link and status | Done |
| Friends | Requests, add friend popover, groups, friend list | Done |
| Settings menu | Header dropdown | Done (holds design tweaks today) |
| Sign up, log in, reset password | Sign up with email, password and handle; log in by handle or email | To design |
| Join by link | What a link opens: game, seats, name field, Take a seat | To design |
| Waiting room | Seats filling, ready flags, host's Start and Remove | To design |
| Game table | One per game: board or cards, seats, turn, clock, resign | To design |
| Game over | Result, scores, Rematch | To design |
| Account settings | Name, handle, avatar colour, password, delete account | To design |
| Empty and error states | No friends yet, expired link, table full, reconnecting | To design |

The header menu is the same everywhere: **Friends · Settings · Sign out** for members, **Settings · Sign in** for guests. The logo leads home.

**Guest quick play**

1. A guest opens the home screen and presses Play now (solo or bots) or Invite (with others).
2. Invite opens the setup dialog; Done shows the table's link and status.
3. Friends open the link, type a name and take a seat in the waiting room.
4. The host starts the game; at game over, anyone can ask for a rematch.

**Member invites friends**

1. A member presses Invite on a game card and sets up the table.
2. They tick friends or press a group button; the dialog shows picked versus open seats.
3. After Done, invited friends see the invite on their home screen and in Friends; online friends see it immediately.
4. Friends accept and land in the waiting room; the link still works for anyone else.

**Adding a friend**

1. A member opens Add friend and sends a request by handle, or shares their friend link. Email is never used to find people.
2. The request appears under Friend requests for both sides: "waiting" for the sender, Accept and Decline for the receiver.
3. On accept, each appears in the other's friend list and can be added to groups.

## Friends and groups

Friendship is mutual and starts with a request; groups are private lists each member keeps for inviting several friends at once.

- **Requests.** Send by handle, or share a friend link (nightlight.games/add/\<handle>); search finds members by handle only, never by email. Received requests can be accepted or declined; sent ones can be cancelled while pending. Declining is quiet: the sender isn't told, the request just leaves their list, and they may ask again later.
- **Friend list.** Shows online status and what a friend is playing ("Online · playing Chess with you"), or when they were last seen. Searchable; online friends first.
- **Removing a friend** removes them from all of your groups.
- **Groups.** Name and colour, chosen by the owner and visible only to them. A friend can be in several groups. Deleting a group keeps the friendships.
- **Using groups.** "Invite group to a game" on the Friends screen, and group buttons in the invite dialog that tick every member.
- **Badges.** The Friends menu item shows how many friend requests are waiting; the home screen shows pending game invites. Both are counted from pending rows, not from a notifications system.

## Playing

Every game happens at a table with a short shareable link; the host sets it up, people join, and the host starts it.

- **Tables and links.** Each table gets a readable slug, e.g. nightlight.games/t/rosy-wren-51. The link stays valid until the game ends, and a little after: 5 minutes after a live game, for a rematch, and a week after a slow game, so players who were away see how it ended. A lobby nobody touches for 24 hours closes.
- **Setup.** Per-game options from the invite dialog: time control, side and bot level for Chess, seats and empty-seat rule for card games, match length for Backgammon. The host can edit setup until the game starts.
- **Seats.** Filled by members, named guests or bots. If "Fill with bots" is on, empty seats get bots at start.
- **Invites.** Members invite friends or whole groups; each invite can be accepted, declined or withdrawn. If more friends are invited than there are seats, the first to accept get them.
- **Live play.** Moves appear instantly for everyone. Timed games run a chess-style clock per player. A bot's clock runs only while it chooses its move, not during the short pause that paces its moves, and an absent player's clock stops while a bot plays for them.
- **Slow play (members only).** Players move whenever they like, over hours or days, with up to 3 days for each move while someone else is in the game. A player who takes longer is out, as when a clock runs out: a two-player game is lost on time, and a bigger one plays on without them if its rules allow. Against bots there is no limit.
- **Dropped connections.** The app reconnects by itself and restores the game. In live games the seat is held for one minute while others see "reconnecting". A player who isn't back by then has left the game: if the game can go on without them (Ludo, Eights, Poker, Dominoes, Yacht and Landlord, with at least two players and one person still in), it does, and their turns are skipped; otherwise they forfeit and the game ends, with everyone else (in Spades, the other team) winning. The rule applies only while someone is still at the table: when the first player comes back to a table everyone had left, the others get a fresh minute. A live game everyone has left ends after 10 minutes and counts for nobody.
- **Ending.** A game ends by finishing normally, resignation, timeout, agreed draw or a player leaving. Rematch opens a new table for the same people; the seat of anyone who has deleted their account is left open, and the host can remove someone who doesn't come.
- **Play counts.** Each member at the table gets +1 for that game when it reaches game over, saved together with the end of the game so that it counts exactly once. Cancelled tables, expired lobbies and abandoned games count nothing.

## Data kept

Nightlight keeps members' accounts and social data, keeps a running game only while it runs, and keeps nothing about guests.

| Data | Kept for | Removed when |
| --- | --- | --- |
| Account: email, password hash, handle, name, avatar colour | Life of the account | Member deletes the account |
| Sessions (one per signed-in device) | Until expiry | Sign out, password reset or expiry |
| Password reset links | Up to about an hour | Used once, or expired |
| Friend requests, with their answer (accepted or declined) | Life of the account | Sender cancels a pending one, or either account is deleted |
| Friendships, groups, group members | Life of the account | Removed by the member, or account deleted |
| Member game: setup, seats, invites, state snapshot | While the game runs, then 5 minutes (live) or a week (slow) | That window after game over ends, or cancelled, expired or abandoned |
| Play counts per game | Life of the account | Account deleted |
| Guest names and guest-only games | Server memory only | Game ends or server restarts |

No move history, replays or ratings are stored, and a result lasts only as long as its finished game (above). A guest at a member's table appears only as a display name on that table's seat while the game runs.

## Out of scope for now

These are deliberately left out of the first version; each can be added later without reshaping the core.

- Mobile app for iOS and Android. The API and protocol already support it; the installable web app covers phones meanwhile.
- Notifications and push ("your move", "Theo invited you"): a notifications table and a push\_tokens table when needed.
- Magic links, emailed codes, passkeys and social login.
- Game history, replays, results, ratings and leaderboards.
- In-game chat, blocking and reporting.
- Spectators.
- Party games that need live voice (Draw & Guess, Werewolf).
- Any ads, purchases or paid tiers.

# Part 2 — Implementation plan

## Architecture and stack

One Go service serves the web app: a JSON API for everything outside a game, and a WebSocket per table for live play, backed by one Postgres database.

&#91;embedded content: system architecture · web app, one Go service, Postgres\]

| Layer | Choice | Why |
| --- | --- | --- |
| Backend | Go: HTTP JSON API, WebSockets (coder/websocket), game engines | Server-authoritative rules, one goroutine per table, few resources |
| Database | Postgres 17, self-hosted beside the server on the same machine, on a volume with daily snapshots | 11 tables; reachable only through a local socket |
| Auth | Own accounts: handle or email plus password, Argon2id hashes, session tokens (a cookie for the web app, a bearer token for other clients) | No third-party auth |
| Email | Transactional provider (Postmark, Resend or SES) with SPF, DKIM, DMARC | Password resets only; avoids the spam folder |
| Web app | Svelte, bevel.css, SVG boards and cards, installable PWA | Light, interactive, matches the designs |
| Bots | Rule-based per game; Stockfish as a separate process for chess, with a short built-in search if Stockfish is missing or still starting | Fills empty seats; Stockfish stays server-side |
| Hosting | One Fly.io Machine (shared CPU, 1 GB) running the server and Postgres; `fly deploy` from the repository root | Thousands of concurrent tables fit on one machine; HTTPS and the fly.dev address come with it |

Because every rule runs on the server and clients receive their legal moves, the web app holds no game logic and cannot cheat, and a mobile app added later can use the same API unchanged.

## Data model

The database has 11 tables in four groups. Only members appear in it; running games are stored temporarily and deleted when they end.

| Table | Group | Key columns | Lifetime |
| --- | --- | --- | --- |
| users | People | id, handle (unique), display name, avatar colour, email (not unique), password\_hash, created\_at | Account |
| sessions | People | id, user\_id, token hash, device, expires\_at | Until sign-out or expiry |
| password\_resets | People | user\_id, token hash, expires\_at, used\_at | Single use, about an hour |
| friend\_requests | Friends | id, from\_user, to\_user, status (pending, accepted or declined), created\_at, answered\_at | Until a pending one is cancelled, or an account is deleted |
| friendships | Friends | user\_a, user\_b (smaller id first), created\_at | Until removed |
| friend\_groups | Friends | id, owner\_id, name, colour | Until deleted |
| group\_members | Friends | group\_id, user\_id | Until removed |
| tables | Running games | id, game, link slug, host\_id, config, phase, version, state snapshot, timestamps, expires\_at | Until expires\_at passes (an idle lobby, or a finished game's window), or cancel |
| seats | Running games | table\_id, seat number, user\_id or guest\_name, is\_bot, ready, joined\_at | Deleted with its table |
| invites | Running games | id, table\_id, from\_user, to\_user, status | Deleted with its table |
| play\_counts | Stats | user\_id, game, plays | Account |

```
users ──< sessions, password_resets, play_counts
users ──< friend_requests >── users
users ──< friendships >── users
users ──< friend_groups ──< group_members >── users
users ──< tables (host)
tables ──< seats >── users (guests are a name only)
tables ──< invites >── users (from and to)
```

Rules the schema enforces:

- A table row exists only if at least one member is seated; guest-only tables never reach the database.
- The state snapshot is rewritten after every move; there is no move log.
- Deleting a table cascades to its seats and invites.
- Removing a friendship also removes that friend from the owner's groups.

## HTTP API

The API has 43 JSON endpoints, plus an event stream and the WebSocket for live play, all under /api (left out of the paths below). Every route needs a member session except those marked public or guest. Members send their session as a cookie (the web app) or a bearer token (other clients); guests send their guest token as `Authorization: Guest <token>`.

| Endpoint | Access | Purpose |
| --- | --- | --- |
| POST /auth/signup | Public | Create an account from email, password, name and handle; the handle must be unique, the email need not be; returns a session |
| POST /auth/login | Public | Sign in with `login` (a handle or an email) and `password`; returns a session. If two accounts on one email share the password, replies 409 shared\_login, asking for the handle |
| POST /auth/logout | Member | End the current session |
| POST /auth/forgot-password | Public | Email a reset link for each account on the email; same reply whether or not the email exists |
| POST /auth/reset-password | Public | Set a new password from the link's code; signs out other sessions |
| POST /auth/change-password | Member | Change password; needs the current one |
| GET /auth/sessions | Member | List signed-in devices |
| DELETE /auth/sessions/{id} | Member | Sign out one device |
| GET /me | Member | Profile, play counts, pending request and invite counts |
| PATCH /me | Member | Change name, handle or avatar colour |
| DELETE /me | Member | Delete the account and its data |
| GET /users/search?q= | Member | Find members by handle prefix; never by email |
| GET /users/{handle} | Member | Public profile and play counts |
| GET /friends | Member | Friends with online status and current game |
| DELETE /friends/{userId} | Member | Remove a friend |
| GET /friend-requests | Member | Received and sent requests |
| POST /friend-requests | Member | Send a request by `handle`; sending again after a decline reopens it |
| POST /friend-requests/{id}/accept | Member | Accept; creates the friendship |
| POST /friend-requests/{id}/decline | Member | Decline a received request |
| DELETE /friend-requests/{id} | Member | Cancel a sent request |
| GET /add/{handle} | Public | Backs the friend-link page: who the link is for and, for a signed-in viewer, how they relate |
| GET /groups | Member | Your groups and their members |
| POST /groups | Member | Create a group |
| PATCH /groups/{id} | Member | Rename or recolour |
| DELETE /groups/{id} | Member | Delete a group; friendships stay |
| POST /groups/{id}/members | Member | Add a friend to the group |
| DELETE /groups/{id}/members/{userId} | Member | Remove a friend from the group |
| GET /health | Public | Health check for deploys and monitoring |
| GET /events | Member | Server-sent event stream while the app is open: keeps the member shown online and prompts refetches, such as {"type":"invites"}; after a reconnect, refetch everything |
| GET /games | Public | Catalogue: names, player counts, setup options |
| POST /tables | Guest | Create a table with game and setup; returns the slug |
| GET /tables/{slug} | Guest | Game, setup, seats and phase; backs the join page |
| PATCH /tables/{slug} | Host | Change setup before the start |
| POST /tables/{slug}/join | Guest | Take a seat; guests send a name and get a guest token |
| POST /tables/{slug}/leave | Guest | Leave a seat before the start |
| POST /tables/{slug}/remove | Host | Take back a player's seat before the start; they may join again |
| POST /tables/{slug}/start | Host | Start the game; bots fill empty seats if enabled |
| DELETE /tables/{slug} | Host | Cancel the table before the start |
| GET /tables/mine | Member | Your running tables, for Your games |
| GET /tables/{slug}/invites | Member | The table's invites and their answers; for members seated there |
| POST /tables/{slug}/invites | Member | Invite friends or groups; a group becomes one invite per member |

Invites waiting for you: GET /invites lists them, POST /invites/{id}/accept and /decline answer them, and DELETE /invites/{id} lets the sender withdraw one.

**Rate limits**

- **Sign-in:** per address, and per account: 10 wrong passwords in 15 minutes, counted together whether the account was named by handle or email, and with change-password and delete-account.
- **Sign-in by email** checks the password against at most the first three accounts on that email, and always does three checks, so its cost and timing don't depend on how many accounts share it. Any further accounts sign in by handle.
- **Hashing passwords** is slow and takes 19 MB, so only as many are hashed at once as the machine has processors. Whoever waits longer than 10 seconds for their turn gets 503 busy and tries again.
- **Password resets:** per address and per email.
- **Sign-up, new tables, friend requests and invites:** per hour.
- **Looking up tables that don't exist:** 30 in 10 minutes, counted per member for members, per address for visitors without a session, and not at all for a guest asking about their own table, so links can't be guessed.
- **Slow requests:** a request has 10 seconds to arrive, its body included.

## WebSocket game protocol

Live play runs over one WebSocket per table at /api/tables/{slug}/live. Clients only ask; the server checks every request and sends each player only what that player may see.

**Connecting.** The first message is hello, carrying the member's session token or the guest token (never in the URL). The server replies welcome, then the full state. The token is checked before the table is looked up: a bad or expired token gets error and the connection closes. A member without a seat at the table, or a table that no longer exists, gets closed with reason not\_found, and the client stops reconnecting.

**Envelope.** Every message is a small JSON object with type, ref (a client request id the server echoes) and v (the table's version, +1 on every change). A move is stale if its v is older than the start of the mover's turn or their own last move; moves other players make meanwhile don't count against it.

**Phases:** lobby → playing → finished, or closed if the host cancels.

| Client sends | When | Effect |
| --- | --- | --- |
| hello | On connect | Authenticate; reply is welcome plus state |
| ready / unready | Lobby | Mark yourself ready |
| start | Lobby, host | Start; bots fill empty seats if enabled |
| move | Playing, your turn | The move, the version seen, and a unique move id |
| resign | Playing | Concede |
| offer-draw / answer-draw | Playing, where allowed | Propose, accept or decline a draw |
| rematch | Finished | Ask for a new table with the same people |
| sync | Any time | Ask for the full state again |
| ping | About every 25 s | Keep the connection alive |

| Server sends | When | Contents |
| --- | --- | --- |
| welcome | After hello | Identity, seat, phase, server time |
| lobby | Any lobby change | Seats, ready flags, bots, open seats, host, setup |
| state | Start, every move, on sync | This player's view: board or own hand, others' card counts, turn, legal moves, last move, scores, version, and in a slow game how long there is to move |
| ack / reject | After each request | Echoes ref; reject gives the reason (not your turn, illegal, stale version, full) |
| clock | Turn changes in timed games | Time left per seat and whose clock runs; clients count down locally |
| presence | Connect or drop | Seat connected or away, and how long it is held |
| offer | Draw or rematch | Who offered what, and whether it is still open; a move withdraws a draw offer |
| game-over | Finished | Result, scores, reason, rematch option |
| closed | The table is cancelled, expires, is abandoned or gone, a guest-only table stops for a restart, or a bug stops the game | Reason (cancelled, expired, abandoned, ended, not\_found, restarting, crashed); the connection ends and the client doesn't reconnect |
| pong | After ping | Nothing else |
| error | Bad message or token | Description; may close the connection |

Moves are tiny and game-specific ("e2e4", "QS", a tile id, a point on the Go board); clients pick from the legal moves the server sent. The full personal view is sent after every move because states are a few kilobytes, which keeps clients from drifting out of step.

**Reconnecting (self-healing)**

- The client detects a drop from a close event, no pong within about 10 seconds, the device going offline, or the app returning from the background.
- It reconnects automatically, waiting 1, 2, 4 seconds and so on up to about 30, with random spread; immediately when the device is back online or the app is foregrounded.
- It shows "Reconnecting…", blocks input, sends hello and redraws from the state it receives. It never queues moves while offline.
- After a drop it may resend an unconfirmed move; the server ignores repeated move ids.
- The server treats a connection as dead after about 60 seconds of silence. One connection per seat: a new one replaces the old.
- A connection that ends without a closed message should be reopened. While the server is restarting it refuses connections with close code 1012 (service restart) and the API answers 503 closing, so clients keep retrying rather than give up.

**Server-side limits.** Messages that don't fit the phase or seat are rejected; message size and rate are capped (for example 10 a second); hidden cards and deck order are never sent unless the rules reveal them. In Mahjong, only players who could claim a discard are asked, so while it may be claimed nobody is told who else is to move or, afterwards, who passed: the state says turns are hidden, and names nobody but the player it is for.

## Table runtime

Each live table is one goroutine that owns all its state and handles events from a single inbox, one at a time, so a game needs no locks and two moves can never race.

**Parts**

- **Registry:** a map from slug to running table; finds, starts, reloads or removes tables. The only shared structure, with its own small lock.
- **Table goroutine:** game state, seats, clocks, version, and one timer for its next deadline.
- **Connection goroutines:** a reader that turns messages into inbox events, and a writer with a bounded queue. A slow client is dropped and reconnects; it can never slow the table.
- **Game engine:** one pure package per game behind a shared interface: new game from setup, legal moves for a player, apply a move, player's view, and the result once over.

**Inbox events:** joined, left, connected, disconnected, ready, start, move, resign, draw offer, rematch; timer events (clock ran out, grace ended, bot's turn, idle too long); and shutdown.

**Life of a table**

1. **Created.** POST /tables asks the registry for a table; it writes a row if a member is involved and starts the goroutine in the lobby phase.
2. **Lobby.** Joins, removals, ready flags and setup edits each send a lobby update. A lobby idle for 24 hours closes itself.
3. **Start.** The engine creates the game, bots take empty seats if enabled, each player gets their own state and clocks start.
4. **Each move.** Check seat, version and move id; apply through the engine (illegal moves get reject); bump the version; for member tables save the snapshot before announcing; send each player their view and the clock; schedule a bot move if it is a bot's turn.
5. **Game over.** Save the end, adding +1 to play\_counts for each member in the same transaction, send game-over, keep a live table 5 minutes for a rematch and a slow game a week so everyone sees the result, then delete its row.

**Persistence (member tables only)**

- The snapshot is written before a move is announced, so players never see a move the server could lose.
- If the write fails, the move is rejected and nothing changes. The position before it is written again soon after, in case only the database's answer was lost.
- Other changes, such as joining, resigning or running out of time, are made even if the write fails. The table then writes again every 15 seconds until it succeeds.
- A live game's row expires a day after its last write, in case the server stops and nobody comes back. A running game renews it. A slow game's row doesn't expire while it is being played.
- The move that ends a game is saved together with the end, so a crash can't leave a finished game open.
- Guest-only tables never touch the database.

**Timers.** Clocks are stored as time left plus when the turn started, so they are exact without ticking. Each table keeps one timer for its earliest deadline.

**Disconnects.** A drop marks the seat away, sends presence and starts the grace timer (live games only). A reconnect cancels it and sends the full state. Grace pauses while nobody is at the table and resumes from where it stopped. When grace ends, the seat leaves play for good and no bot takes it; resigning and running out of time do the same. While at least two other people are still in the game, it goes on without the seat if the game can (Ludo, Poker, Yacht, Eights, Dominoes, Landlord); Hearts and Mahjong end there, won by whoever of the people still playing is ahead, with ties sharing the win. When only one person is left, that person wins on their own. In Spades, a team game, the player's side loses, partner included, and the other side wins. Grace pauses however the last connection goes, and a player whose grace ran out at the same moment as another's can't win the game the other's leaving ends.

**Slow games.** After about 10 minutes with nobody connected, the table saves and stops. The next hello or invite acceptance makes the registry reload it from its snapshot. Whoever has run out of time by then is taken out as it loads, before anyone sees it.

**Bugs.** A panic in a game's rules stops that table and no other. A member table goes back to its last save, and its players reconnect to it as after a restart; one that panics three times is closed for good, and so, at once, is a guest-only table, which has no save.

**Deploys.** On shutdown the server stops creating tables, member tables save their snapshot, and guest-only tables either finish or are sent closed. After the restart, member tables reload when players reconnect. Connections and requests that arrive while it stops get close code 1012 or 503 closing.

## Milestones

The build runs in seven milestones; guests can play three games after M3, and the full social app lands with M5.

M0 · Foundations: Go service skeleton, Postgres migrations, CI, and one-command deploy to a single server. Done when: an empty app deploys and serves a health check.
M1 · Game engine: the shared engine interface plus Chess, Four in a Row and Hearts, each with a simple bot and rule tests. Done when: bot-versus-bot games of all three play to the end in tests.
M2 · Live tables: registry, table goroutines, WebSocket protocol, reconnects, guest tokens and links. Done when: two browsers finish a game over a link and survive a dropped connection.
M3 · Web app, first playable: intro, home, join page, waiting room, three game tables, game over and rematch. Done when: a guest goes from home to rematch without help.
M4 · Accounts: sign up, log in, password reset, sessions, saved member tables, slow games, play counts. Done when: a member game survives a restart and counts exactly once.
M5 · Friends and invites: friend requests, groups, Friends screen, invite dialog with friends, pending invites on home. Done when: inviting a group from one dialog seats its members.
M6 · Game waves: the other 13 games in waves of three or four, simplest first (Solitaire, Checkers, Eights, Backgammon). Done when: all 16 games are playable, with bots where seats can be empty.

M6 can run alongside M4 and M5, since each new game only touches the engine and its own table screen.

## Risks and open questions

The largest risk is the per-game work: each game needs rules, a bot and its own table screen, so the catalogue is the real schedule.

**Risks**

- **Rules effort varies widely.** Four in a Row takes a day; Poker, Spades and Landlord take weeks with bots. Mitigation: ship in game waves (see Milestones) and keep the engine interface small.
- **Restarts end guest-only games.** Mitigation: deploy when no guest tables run, or wait for them to finish.
- **Reset emails landing in spam.** Mitigation: a transactional provider with SPF, DKIM and DMARC on your own domain, plus a "check spam" hint.
- **Password security.** Mitigation: slow hashes, rate limits on login and reset, single-use reset links, sign-out of other sessions after a reset.
- **Trademarks.** Mitigation: generic names and original art for every game; check before launch (not legal advice).

**Open questions**

- [x] Keep Mahjong and Go, which the current designs show, or replace them with games from the common list? Keep both.
- [x] Self-host Postgres or use a managed one? Self-hosted, on the server's own Fly Machine.
- [x] Count wins as well as plays? No: only games played are counted.
- [ ] Add email verification at sign-up now or later?
- [x] After a live disconnect: bot takes over, or others may claim the win? Neither. The seat is held for a minute; then the game goes on without the player if it can, and otherwise they forfeit.
- [ ] Register nightlight.games (the app is named Nightlight).
