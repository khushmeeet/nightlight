# Nightlight web app

The browser app for Nightlight: a single-page SvelteKit app (Svelte 5, TypeScript, Tailwind CSS v4) that talks to the Go server in `../server`.

## Developing

Start the Go server on port 8080, with `NIGHTLIGHT_TRUSTED_ORIGINS=http://localhost:5173` so it accepts requests from the dev server. Then:

```sh
bun install
bun run dev
```

Vite proxies `/api`, including the live table WebSockets, to `NIGHTLIGHT_API` (default `http://localhost:8080`).

## Checks

```sh
bun run check      # svelte-check
bun run lint       # eslint
bun run test:unit  # component tests (*.svelte.spec.ts), in Chromium
bun run test:e2e   # builds, then runs Playwright against the build, no server needed
```

CI runs all four on every pull request that changes `client/` (`.github/workflows/client.yml`).

## Building

`bun run build` writes a static app to `build/`. Paths that are not files fall back to `index.html`, so the app's router handles them. The Go server serves it when `NIGHTLIGHT_WEB_DIR` points at that folder: files under `_app/immutable` are cached for a year, everything else is checked on every load. The deploy image builds the app and serves it this way (`../deploy/README.md`).

## Where things are

- `src/app.css`: design tokens (colours, shadows, animations) in Tailwind's `@theme`.
- `src/lib/ui.ts`: shared class strings for buttons, fields, panels and chips.
- `src/lib/api.ts`: the REST client and its types.
- `src/lib/state.svelte.ts`: the session and shared lists, kept fresh by the server's event stream.
- `src/lib/live.svelte.ts`: one table's WebSocket, with reconnects and acks.
- `src/lib/components`: shared pieces (header, cards, dialogs, invite and add-friend popovers).
- `src/lib/games`: a board for each game. Each lays out the table and its side panel with `table/GameLayout.svelte`; card games draw the classic deck from `cards/` (its symbols are in `cards/deck-defs.svg`, from the Round 3 reference). Moves are animated with `motion.svelte.ts` and heard through `sound.svelte.ts`, which plays the recordings in `sounds/` (their sources are in its README).
- `src/lib/table`: the join card, waiting room and game table.
- `src/routes`: the screens.
