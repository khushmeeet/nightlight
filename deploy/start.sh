#!/bin/bash
# Runs Postgres and the Nightlight server side by side in one machine.
#
# Postgres starts first, through the image's own entrypoint, which creates
# the database on first boot. It takes no TCP connections, only the Unix
# socket, so nothing outside this machine can reach it and it needs no
# password.
#
# On SIGTERM or SIGINT the server stops first, saving its member tables,
# then Postgres. If either exits on its own, the other is stopped too and
# the script fails, so the machine restarts as a whole rather than running
# half broken.
set -uo pipefail

socket=/var/run/postgresql
export POSTGRES_USER=nightlight POSTGRES_DB=nightlight POSTGRES_HOST_AUTH_METHOD=trust
export DATABASE_URL="postgres://nightlight@/nightlight?host=$socket"

say() { echo "start: $*" >&2; }

# await PID...: waits, through any signals, until one of the processes
# exits, then sets $first to its id and $status to its exit status.
await() {
	while :; do
		unset first
		wait -n -p first "$@"
		status=$?
		# A trapped signal cuts wait short and leaves $first unset; 127
		# means none of them is left to wait for.
		if [ -n "${first:-}" ] || [ "$status" -eq 127 ]; then return; fi
	done
}

app='' stopping='' told=''
# stop_app asks the server to stop, once: a second signal would make it
# quit at once without saving its tables.
stop_app() {
	if [ -n "$app" ] && [ -z "$told" ]; then
		told=1
		kill -TERM "$app" 2>/dev/null
	fi
}
trap 'stopping=1; stop_app' TERM INT

# setsid gives each child its own process group, so a signal meant for this
# script, such as Ctrl-C in a terminal, reaches them only as it sends them.
setsid docker-entrypoint.sh postgres -c listen_addresses= &
pg=$!

# On first boot the entrypoint runs a temporary server on the same socket
# while it creates the database; the real one keeps the entrypoint's id.
ready() {
	[ "$(head -n1 "$PGDATA/postmaster.pid" 2>/dev/null)" = "$pg" ] &&
		pg_isready -q -h "$socket" -U nightlight -d nightlight
}
(until ready; do sleep 0.2; done) &
waiter=$!
await "$pg" "$waiter"
if [ "$first" = "$pg" ]; then
	kill "$waiter" 2>/dev/null
	say "Postgres exited with status $status before it was ready"
	exit $((status ? status : 1))
fi
if [ -n "$stopping" ]; then
	kill -INT "$pg"
	await "$pg"
	exit 0
fi

setsid gosu nightlight nightlight &
app=$!
if [ -n "$stopping" ]; then stop_app; fi

await "$app" "$pg"
if [ "$first" = "$app" ]; then
	code=$status
	if [ -z "$stopping" ]; then
		say "the server exited with status $status"
		code=$((status ? status : 1))
	fi
	kill -INT "$pg" # fast shutdown: the server has already let go
	await "$pg"
else
	say "Postgres exited with status $status; stopping the server"
	code=$((status ? status : 1))
	stop_app
	await "$app"
fi
exit "$code"
