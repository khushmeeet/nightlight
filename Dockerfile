# syntax=docker/dockerfile:1
#
# The Nightlight server, the web app it serves and its Postgres database in
# one image, for a single Fly Machine with a volume at /data. deploy/start.sh
# runs the server and Postgres; fly.toml describes the machine. Build from
# the repository root.

# The web app, built to static files. The same Bun version as CI.
FROM oven/bun:1.4.4 AS web
WORKDIR /src
COPY client/package.json client/bun.lock client/.npmrc ./
RUN --mount=type=cache,target=/root/.bun/install/cache bun install --frozen-lockfile
COPY client/ ./
RUN bun run build

FROM golang:1.27-trixie AS build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY server/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/nightlight ./cmd/nightlight

# The official Postgres image, the same major version as development and CI,
# with Debian's Stockfish added for the chess bot.
FROM postgres:17-trixie
RUN apt-get update \
    && apt-get install -y --no-install-recommends stockfish \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --no-create-home --shell /usr/sbin/nologin nightlight
COPY --from=build /out/nightlight /usr/local/bin/nightlight
COPY --from=web /src/build /usr/local/share/nightlight/web
COPY deploy/start.sh /usr/local/bin/start
ENV PGDATA=/data/postgres \
    NIGHTLIGHT_ADDR=:8080 \
    NIGHTLIGHT_WEB_DIR=/usr/local/share/nightlight/web \
    NIGHTLIGHT_STOCKFISH=/usr/games/stockfish
EXPOSE 8080
# The Postgres image stops with SIGINT; start.sh wants SIGTERM, which it
# hands to the server first.
STOPSIGNAL SIGTERM
ENTRYPOINT ["start"]
