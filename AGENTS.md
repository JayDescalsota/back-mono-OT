# Backend AI Instructions (ot/back — Go + gqlgen + Bun + Postgres)

## Table naming convention
New tables MUST be named `{service}_{name}`, where `{service}` is the
service that mainly owns the table:
`booking_appointments`, `booking_appointment_types`, `booking_disciplines`,
`tenant_roles`, `tenant_permissions`, `patient_goals`, `messaging_threads`, ...

Legacy exceptions (predate the rule, do not rename without asking):
`patients`, `users`, `apps`, `modules`.

## Backend workflow
- Rebuild + restart the app only when the change must be reflected in the running
  container (Go code, GraphQL schema/generated code, or migrations): `docker compose build app`
  then `docker compose up -d app` (workdir: `D:\Code\ot\back`). Docs, comments,
  tests, and frontend-only changes do not need a rebuild.
- Do not run build, lint, or test suites after every task by default. Run only the
  targeted checks needed to verify the change, and run the full suite when the scope
  or risk justifies it.
- Migrations live in `migrations/` (`NN_NN_name.up.sql` / `.down.sql`) and are
  tracked in `schema_migrations`. Keep one schema + one data migration per
  domain (`NN_01_*_init`, `NN_02_*_data`); fold follow-ups into them instead
  of stacking numbered migrations while pre-production. The live DB is the
  `clinic_postgres` container (`clinic` database); apply new migrations with
  psql and record them in `schema_migrations` like `app.sh` does.

## Conventions
- Bun models mirror tables 1:1 (`services/<svc>/db/models.go`).- Adding a GraphQL type: schema.graphqls → gqlgen.yml binding →
  `go run github.com/99designs/gqlgen generate` → resolver in
  `graph/schema.resolvers.go`. If generation fails on its own new references,
  temporarily stub the service usage, generate, then restore.
- `services/booking/graph/model/models_gen.go` is a hand-kept mirror of the
  root generated input types — update it in lockstep when inputs change.
- `tenant_permissions` are code-seeded definitions; page modules live in the
  `modules` DB table (queried via `modules`); role→permission LINKS are data.

## Production (single container)
- `docker-compose.prod.yml` runs only the app. Redis runs inside that same
  container bound to `127.0.0.1:6379` (`docker-entrypoint-prod.sh`); Postgres is
  external/managed and comes from `DB_URL`.
- Copy `.env.prod.example` to `.env.prod`, fill it in, then:
  `docker compose -f docker-compose.prod.yml up -d --build`.
- Migrations run automatically at container start via `migrate-prod.sh`
  (idempotent through `schema_migrations`); set `RUN_MIGRATIONS=false` to
  disable. Manual run: `./app.sh migrate-prod`.
- The prod entrypoint forces `REDIS_ADDR=127.0.0.1:6379`, so PaaS-injected
  Redis hostnames are ignored; Redis always runs inside the app container.
