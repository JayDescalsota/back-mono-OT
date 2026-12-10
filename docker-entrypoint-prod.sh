#!/bin/sh
# Production entrypoint: run Redis (cache + SSE streams) inside the same
# container as the monolith, bound to loopback so it is never exposed.
set -eu

redis_port="${REDIS_PORT:-6379}"
redis_dir="${REDIS_DIR:-/var/lib/redis}"
mkdir -p "$redis_dir"

set -- redis-server \
	--bind 127.0.0.1 \
	--port "$redis_port" \
	--dir "$redis_dir" \
	--appendonly yes \
	--appendfsync everysec \
	--save ""
if [ -n "${REDIS_PASSWORD:-}" ]; then
	set -- "$@" --requirepass "$REDIS_PASSWORD"
fi
"$@" &
redis_pid=$!

# Always use the Redis in this container, even on platforms that inject a
# REDIS_ADDR pointing at a separate service (Render, Railway, etc.).
export REDIS_ADDR="127.0.0.1:${redis_port}"
export REDISCLI_AUTH="${REDIS_PASSWORD:-}"

attempt=0
until redis-cli -h 127.0.0.1 -p "$redis_port" ping 2>/dev/null | grep -q PONG; do
	attempt=$((attempt + 1))
	if [ "$attempt" -ge 50 ]; then
		echo "embedded redis did not become ready" >&2
		exit 1
	fi
	sleep 0.1
done

if [ "${RUN_MIGRATIONS:-true}" != "false" ]; then
	/app/migrate-prod.sh
fi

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
