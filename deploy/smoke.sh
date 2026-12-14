#!/bin/bash
# Checks the deploy image end to end on this machine: it boots on an empty
# volume, answers the health check with Stockfish found, keeps a member
# across a restart, serves the web app and stops cleanly when asked.
#
#   deploy/smoke.sh [image]    default: builds nightlight:smoke first
set -euo pipefail

image=${1:-}
if [ -z "$image" ]; then
	image=nightlight:smoke
	docker build -t "$image" "$(dirname "$0")/.."
fi

name=nightlight-smoke-$$
volume=$name
port=${SMOKE_PORT:-18080}
base=http://localhost:$port

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm "$volume" >/dev/null 2>&1 || true
}
trap cleanup EXIT

fail() {
	echo "smoke: FAIL: $*" >&2
	echo "--- container logs ---" >&2
	docker logs "$name" >&2 2>&1 || true
	exit 1
}

boot() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker run -d --name "$name" -p "$port:8080" -v "$volume:/data" \
		-e NIGHTLIGHT_SECRET=smoke-test-secret-smoke-test-secret \
		-e NIGHTLIGHT_BASE_URL="$base" \
		"$image" >/dev/null
	for _ in $(seq 120); do
		if [ "$(curl -s "$base/api/health")" = '{"ok":true}' ]; then return; fi
		if [ "$(docker inspect -f '{{.State.Running}}' "$name")" != true ]; then
			fail "the container exited while starting"
		fi
		sleep 0.5
	done
	fail "no healthy answer from $base/api/health within a minute"
}

# stop asks the container to stop as Fly does and expects a clean exit.
stop() {
	docker stop -t 30 "$name" >/dev/null
	code=$(docker inspect -f '{{.State.ExitCode}}' "$name")
	[ "$code" = 0 ] || fail "stopping exited with status $code"
}

post() {
	curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "$2" "$base$1"
}

account='{"name":"Smoke","handle":"smoke","email":"smoke@example.com","password":"correct horse battery"}'
login='{"login":"smoke","password":"correct horse battery"}'

echo "smoke: first boot on an empty volume"
boot
if grep -q 'no Stockfish' <<<"$(docker logs "$name" 2>&1)"; then
	fail "the server did not find Stockfish"
fi

echo "smoke: the web app"
# The home page and any other app path get the built index.html, which
# loads the app's hashed scripts; those are kept for a year.
for page in / /signin; do
	html=$(curl -s "$base$page")
	grep -q '/_app/immutable/' <<<"$html" || fail "$page did not answer with the built web app"
done
script=$(grep -o '/_app/immutable/[^"]*\.js' <<<"$html" | head -n1)
cache=$(curl -s -o /dev/null -D - "$base$script" | tr -d '\r' | sed -n 's/^[Cc]ache-[Cc]ontrol: //p')
[ "$cache" = "public, max-age=31536000, immutable" ] || fail "$script was served with Cache-Control '$cache'"

status=$(post /api/auth/signup "$account")
[ "$status" = 201 ] || [ "$status" = 200 ] || fail "signup answered $status"

echo "smoke: restart"
stop
boot
status=$(post /api/auth/login "$login")
[ "$status" = 200 ] || fail "login after the restart answered $status"
stop

grep -q '"msg":"shutting down"' <<<"$(docker logs "$name" 2>&1)" || fail "the server never logged its shutdown"
echo "smoke: ok"
