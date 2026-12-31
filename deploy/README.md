# Deploying Nightlight

Nightlight runs on one [Fly.io](https://fly.io) Machine: the Go server and
its Postgres 17 database side by side, with the database on a Fly volume.
The server also serves the web app, built into the image from `client/`,
so the app and the API share one address and the session cookie just
works.

| File | What it does |
| --- | --- |
| `../Dockerfile` | Builds the web app and the server and adds them, with Debian's Stockfish, to the official Postgres image |
| `../fly.toml` | The machine: region, size, volume, health check, shutdown time |
| `start.sh` | Starts Postgres, then the server; stops the server first so it can save its tables |
| `smoke.sh` | Checks the image locally: first boot, health check, the web app, a member kept across a restart, a clean stop |

Postgres listens only on its Unix socket inside the machine, so it has no
password and nothing outside the machine can reach it. The server runs as
an unprivileged `nightlight` user.

## Deploy

Merging a pull request into main deploys it, if it changes anything in
the image (`server/`, `client/`, `deploy/`, the `Dockerfile` or
`fly.toml`). The Image workflow runs `smoke.sh` and all the server's checks
first and deploys only if both pass, then checks `/api/health`. The checks
take about seven minutes. If one fails for a reason that has nothing to do
with the merge, "Re-run failed jobs" on that run checks again and deploys.
To deploy main without a merge, open the Image workflow in the Actions tab
and press "Run workflow".

The workflow signs in to Fly with the `FLY_API_TOKEN` repository secret, a
deploy token that can manage this app and nothing else. To make a new one,
for example when it expires or leaks:

```sh
fly tokens create deploy -x 8760h | gh secret set FLY_API_TOKEN
```

To deploy by hand, from the repository root:

```sh
fly deploy
```

or `make deploy` from `server/`. Fly builds the image on its own builder,
stops the machine, and starts it on the new image. A change to the web app
alone needs a deploy too, with the same restart. The site is offline for
a few seconds; member tables reload when their players reconnect, and
guest-only games end (see the spec's Deploys section).

Then check it:

```sh
curl https://nightlight.games/api/health      # {"ok":true}
fly logs
```

and open <https://nightlight.games> for the web app (nightlight.fly.dev still
works too).

Before deploying a change to the image, run `make smoke` from `server/`
(it needs Docker). CI runs the same check on every pull request.

## First-time setup

Do this once, after `fly auth login`:

```sh
fly apps create nightlight
fly secrets set --stage NIGHTLIGHT_SECRET="$(openssl rand -hex 32)"
fly deploy
fly tokens create deploy -x 8760h | gh secret set FLY_API_TOKEN
```

The first deploy creates the machine and its 1 GB volume, and the first
boot creates the database. `NIGHTLIGHT_SECRET` signs guest tokens: keep it
the same, or guests lose their seats after the next deploy.

## Settings

Fixed settings are in `[env]` in `fly.toml`. Secrets go in with
`fly secrets set`, which restarts the machine unless you pass `--stage`.

| Variable | Where | Notes |
| --- | --- | --- |
| `NIGHTLIGHT_SECRET` | secret | Required; 32 characters or more |
| `NIGHTLIGHT_BASE_URL` | `fly.toml` | The public address, used in emailed links; change it with the domain |
| `NIGHTLIGHT_TRUST_PROXY` | `fly.toml` | Reads client addresses for rate limits from Fly's proxy |
| `NIGHTLIGHT_TRUST_CLOUDFLARE` | `fly.toml` | Reads the visitor's address from `CF-Connecting-IP` on requests from Cloudflare's addresses, for a domain proxied through Cloudflare; harmless without the proxy |
| `NIGHTLIGHT_SMTP_HOST`, `_PORT`, `_USERNAME`, `_PASSWORD`, `NIGHTLIGHT_MAIL_FROM` | secrets | Until `NIGHTLIGHT_SMTP_HOST` is set, emails, password reset links included, only go to the log |

## Database

Open `psql` on the machine:

```sh
fly ssh console -C "psql -h /var/run/postgresql -U nightlight nightlight"
```

**Backups.** Fly snapshots the volume daily and keeps each snapshot for 14
days. A machine can't switch volumes, so to restore a snapshot, clone the
machine onto a restored copy and destroy the old machine. Its volume stays
behind, to delete once the restore looks right:

```sh
fly volumes list                                  # the volume and its machine
fly volumes snapshots list <volume-id>
fly machine clone <machine-id> --from-snapshot <snapshot-id>
fly machine destroy <machine-id> --force          # the old machine
```

Both machines serve players for the minute between the last two commands.

For a copy on your own computer, dump the database to the volume and
download it:

```sh
fly ssh console -C "pg_dump -h /var/run/postgresql -U nightlight -Fc -f /data/nightlight.dump nightlight"
fly ssh sftp get /data/nightlight.dump
fly ssh console -C "rm /data/nightlight.dump"
```
