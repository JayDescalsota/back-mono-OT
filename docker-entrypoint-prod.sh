#!/bin/sh
# Production entrypoint: run Redis (cache + SSE streams) inside the same
# container as the monolith, bound to loopback so it is never exposed.
set -eu

redis_dir="${REDIS_DIR:-/var/lib/redis}"
mkdir -p "$redis_dir"

set -- redis-server \
	--bind 127.0.0.1 \
	--port 6379 \
	--dir "$redis_dir" \
	--appendonly yes \
	--appendfsync everysec \
	--save ""
if [ -n "${REDIS_PASSWORD:-}" ]; then
	set -- "$@" --requirepass "$REDIS_PASSWORD"
fi
"$@" &
redis_pid=$!

./server &
server_pid=$!

stop() {
	kill -TERM "$server_pid" 2>/dev/null || true
	wait "$server_pid" 2>/dev/null || true
	kill -TERM "$redis_pid" 2>/dev/null || true
	wait "$redis_pid" 2>/dev/null || true
}
trap 'stop; exit 0' TERM INT

status=0
wait "$server_pid" || status=$?
stop
exit "$status"
