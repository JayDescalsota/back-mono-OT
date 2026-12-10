#!/bin/sh
# Apply pending migrations to the production database.
# Idempotent: uses the same schema_migrations bookkeeping as app.sh.
set -eu

if [ -z "${DB_URL:-}" ]; then
	echo "DB_URL is required" >&2
	exit 1
fi

migration_dir="${MIGRATION_DIR:-/app/migrations}"
psql="${PSQL:-psql}"

if [ ! -d "$migration_dir" ]; then
	echo "migration directory not found: $migration_dir" >&2
	exit 1
fi

"$psql" "$DB_URL" -v ON_ERROR_STOP=1 -q -c '
	CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		dirty BOOLEAN NOT NULL DEFAULT false,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
'

for migration in "$migration_dir"/*.up.sql; do
	[ -f "$migration" ] || continue
	filename="$(basename "$migration")"
	version="${filename%.up.sql}"

	state="$("$psql" "$DB_URL" -Atq -v version="$version" -f - <<'SQL'
SELECT CASE WHEN dirty THEN 'dirty' ELSE 'clean' END FROM schema_migrations WHERE version = :'version';
SQL
)"
	if [ "$state" = "clean" ]; then
		continue
	fi

	down_migration="${migration%.up.sql}.down.sql"
	if [ "$state" = "dirty" ] && [ -f "$down_migration" ]; then
		echo "rolling back dirty $filename"
		"$psql" "$DB_URL" -v ON_ERROR_STOP=1 -q -f "$down_migration" >/dev/null 2>&1 || true
		"$psql" "$DB_URL" -v ON_ERROR_STOP=1 -q -v version="$version" -f - >/dev/null <<'SQL'
DELETE FROM schema_migrations WHERE version = :'version';
SQL
	fi

	echo "applying $filename"
	"$psql" "$DB_URL" -v ON_ERROR_STOP=1 -q -v version="$version" -f - >/dev/null <<'SQL'
INSERT INTO schema_migrations (version, dirty) VALUES (:'version', true)
ON CONFLICT (version) DO UPDATE SET dirty = true;
SQL
	if ! "$psql" "$DB_URL" -v ON_ERROR_STOP=1 -q -f "$migration" >/dev/null; then
		echo "migration failed: $filename (marked dirty)" >&2
		exit 1
	fi
	"$psql" "$DB_URL" -v ON_ERROR_STOP=1 -q -v version="$version" -f - >/dev/null <<'SQL'
UPDATE schema_migrations SET dirty = false, applied_at = NOW() WHERE version = :'version';
SQL
done

echo "migrations up to date"
