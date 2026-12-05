# Quickstart

## Prerequisites

- Go 1.25+
- PostgreSQL
- make
- golang-migrate for pending migrations; Air only for watch mode
- sqlc only when changing queries/generated repository code

## Run locally

For a fresh database and the permission-menu feature, use the
[permission-menu local test](../README.md#local-permission-menu-test) instead.
Migration `000015` requires an existing active bootstrap user.
The current menu contract needs migrations through `000018`. For an existing
DB, inspect/backup it and apply pending migrations without recreating users.
See the [three-service runbook](../../ai/context/local-development.md).

```bash
# from go-api/
# apply database migrations
make migrate-up DB_URL='postgresql://postgres:postgres@localhost:5432/go_api?sslmode=disable'

# run gRPC + HTTP health server
make run
```

Runtime configuration is separate from `DB_URL`; use
`make run CONFIG=<config-path>` or the documented database env overrides.
`make dev` uses Air for reload. `make sqlc`/`make tidy` are not required on
every startup; run them only for relevant query/dependency changes.

## Build

```bash
make build
```

Output binary: `bin/grpc`

## Health check

```bash
curl -i http://localhost:5101/livez
curl -i http://localhost:5101/readyz
curl -i http://localhost:5101/healthz
```

Expected:

- `/livez` => `live`
- `/readyz` => `ok`
- `/healthz` => `ok`
