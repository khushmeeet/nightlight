# Nightlight: Round 3 screen references

Static HTML and CSS snapshots of the Round 3 designs, including every game table and the classic deck, for use as a visual and structural reference when building the Svelte app. There is no JavaScript. Every interactive part is shown in one fixed state, and the pages link to each other.

## Files

| File | Screen and state |
| --- | --- |
| `styles.css` | Shared styles for every page |
| `intro.html` | First visit: illustration, one paragraph, "Go to the games" |
| `home.html` | Signed-in member: profile panel, Your games, game grid |
| `home-guest.html` | Signed-out visitor: guest name panel, no Friends menu |
| `home-join-code.html` | Member home with "Join with code" opened |
| `home-invite-setup.html` | Invite dialog for Hearts: table options and Invite friends |
| `home-invite-ready.html` | Invite dialog after Done: settings, invited friends, link |
| `friends.html` | Friends: requests, groups sidebar, friend list |
| `friends-add-friend.html` | Add friend popover open, with one sent request |
| `friends-group.html` | Thursday chess group selected |

### Game tables

| File | Screen and state |
| --- | --- |
| `games.css` | Shared styles for the game screens and the deck sheet |
| `chess.html` | Chess with Theo: board, clocks, move list, draw and resign |
| `hearts.html` | Hearts, four players: trick in the middle, playable cards raised, scores |
| `go.html` | Go, 13 by 13, board on the page (no table surface) |
| `mahjong.html` | Riichi Mahjong: discard ponds, wall count, hand with drawn tile, dora |
| `solitaire.html` | Klondike, draw three, with the classic deck |
| `eights.html` | Crazy Eights: draw and discard piles, suit to follow, hand |
| `landlord.html` | Landlord (property trading) board, roll dice state |
| `landlord-buy.html` | Landlord after rolling: deed card with Buy or Auction |
| `backgammon.html` | Backgammon, match to 5: dice, doubling cube, pip counts |
| `ludo.html` | Ludo, four players, roll dice state |
| `ludo-move.html` | Ludo after rolling a 5: movable tokens glow |
| `checkers.html` | Checkers, you play red, mandatory capture |
| `checkers-capture.html` | Checkers with a piece selected and its capture square shown |
| `classic-deck.html` | Classic deck sheet: all hearts and spades, court cards, red and blue backs |

## Notes for building

- **Colours are final values.** The design file used tint variables for experiments; here they are resolved to the chosen warm palette. The accent colours are blue `#1a5ae0` (primary actions), green `#2b8254` / `#1f6a44` (Resume, leather panel) and warm greys from `#292117` (text) down to `#fcf8f0` (soft backgrounds).
- **Many styles are inline** because that is how the designs were built. Shared pieces (buttons `.btn`, `.btn-primary`, `.btn-go`, `.btn-sm`; fields `.field`; `.panel`, `.chip`, `.seg`, `.dlg*`, `.fpick`, `.gchip`, `.side`, `.frow`) are classes in `styles.css`. Turn the repeated inline patterns into components.
- **Illustrations and icons are inline SVG**, including the leather texture on the profile panel (an SVG noise filter). No image files or web fonts are needed; type is `system-ui`.
- **Hover, focus and press states** are in `styles.css`. Dropdowns and dialogs use the `drop`, `dlgin` and `dlgfade` animations.
- **Header menu:** members see Friends · Settings · Sign out, guests see Settings · Sign in. In the designs, Settings opened a panel of design experiments, which is left out here. The real Settings screen is still to be designed.
- **Game grid:** the designs show 8 games (Chess, Go, Mahjong, Solitaire, Hearts, Eights, Landlord, Backgammon). The product spec proposes a 14-game catalogue, and keeping Mahjong and Go is still an open question.
- **Game screens** link to `games.css`, not `styles.css`. They share one layout: a top bar with the game icon, title, table link field and Leave table, then the table on the left and a 300px side panel on the right.
- **Two table styles.** Card and tile games (Chess, Hearts, Mahjong, Solitaire, Eights) sit on the illustrated green table. Board games (Go, Landlord, Backgammon, Ludo, Checkers) use "No table": the board sits on the page with a soft shadow, and the page column narrows to 940px so the board and panel line up with the header.
- **Page classes.** Each game page has a body class such as `p-chess`. A few rules in `games.css` differ between screens and are scoped with these classes.
- **Fonts.** Game pages load Bodoni Moda from Google Fonts for card indices, Mahjong numerals and the Landlord title. Everything else is `system-ui`.
- **Cards, tiles, pieces and boards are inline SVG.** Card faces use shared symbols (`vc-K`, `vc-Q`, `vc-J`, suits `s-heart` etc.) defined once per page.
- **Game logic is not included.** Moves, legal-move highlights, captures, dice and clocks are shown as fixed states. The design file has working click-throughs for each game.
- **Not designed yet:** sign up and log in, join-by-link page, waiting room, game over, account settings, empty and error states.
