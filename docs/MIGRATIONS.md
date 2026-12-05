# Database Migration Guide

Updated 2026-12-05. The project uses golang-migrate and versioned SQL in
[db/migrations](../db/migrations/). Run migrations explicitly; starting Go,
BFF or FE does not apply them. See the
[three-service runbook](../../ai/context/local-development.md).

## Files and current feature migrations

Each version has `{VERSION}_{description}.up.sql` and `.down.sql`.
Versions are zero-padded, sequential and never rewritten after deployment.

| Version | File prefix | Purpose |
| --- | --- | --- |
| 12 | `000012_create_games` | Game metadata/lifecycle |
| 13 | `000013_create_menu_items` | Menu configuration |
| 14 | `000014_seed_game_admin_actions` | System/Game Management actions and menu |
| 15 | `000015_bootstrap_administrator` | Administrator assignment for the active bootstrap email |
| 16 | `000016_menu_default_views` | Saved default VIEW and menu invalidation/nested folders |
| 17 | `000017_seed_iam_menu` | IAM resource/action/menu seeds |
| 18 | `000018_menu_descriptions` | Optional descriptions, maximum 500 characters |

The current worktree needs migrations through 18. An observed local version
is only a snapshot; always inspect the target DB before changing it.

## Tool installation and PATH

```bash
# Only if the tool is missing:
make migrate-tool-install

GO_TOOLS_BIN="$(go env GOBIN)"
if [ -z "$GO_TOOLS_BIN" ]; then GO_TOOLS_BIN="$(go env GOPATH)/bin"; fi
"$GO_TOOLS_BIN/migrate" -version
```

Go install may succeed even when `migrate` is not on shell PATH. Current
make targets resolve the binary through GOBIN or GOPATH/bin; use those targets
or the explicit path above, rather than rewriting the Makefile.

## DB_URL is not runtime YAML

Makefile requires a supplied `DB_URL`; it does not auto-load `.env`, read a
DSN from `configs/config.yml`, or derive it from runtime `GOAPI_DB_*`.

```bash
# From go-api/, use your actual target DB. Do not commit its credentials.
export DB_URL='postgres://<user>:<password>@localhost:5432/<database>?sslmode=disable'
make migrate-status DB_URL="$DB_URL"
```

If no migration table exists yet, the CLI may report no version; first verify
that this is the intended empty database. For existing databases, inspect
schema/data and take a backup before applying pending migrations.

```bash
make migrate-up DB_URL="$DB_URL"
# Equivalent direct CLI after configuring GO_TOOLS_BIN above:
"$GO_TOOLS_BIN/migrate" -path db/migrations -database "$DB_URL" up
```

Docker is optional, not a local prerequisite. On macOS Docker Desktop,
`localhost` inside the migration container is not the host DB; use an
appropriate container network/host address such as `host.docker.internal`.

## Bootstrap Administrator

Migration 15 requires an existing, non-deleted ACTIVE user with email
`lamquangmanh@gmail.com`. It assigns the reserved role, not a password, and
does not create/reset the account.

- **Existing DB:** do not repeat empty-DB setup or recreate users. Check the
  expected account and migration state, then run only pending migrations.
- **New empty test DB:** apply 1–14, create the active bootstrap user with a
  bcrypt hash, then apply 15–18. The exact walkthrough is in the
  [Go README](../README.md#local-permission-menu-test).
- Use application password writes for ordinary users; these already hash
  bcrypt. Direct SQL bootstrap must store a compatible hash.
- Administrator cannot be assigned through app create/update-user APIs.

The error `bootstrap administrator requires active user ...` means this
precondition failed. Check the correct database/email/status/deleted state;
do not reset the whole DB or blindly force its version.

## Version and dirty state

```bash
make migrate-status DB_URL="$DB_URL"
psql "$DB_URL" -c 'SELECT version, dirty FROM schema_migrations;'
```

golang-migrate stores the current state, not a row-per-migration history.
A clean version-18 example is one row with `version = 18`, `dirty = false`.

If a migration fails:

1. Stop further migrations; inspect the failed SQL and logs.
2. Confirm schema/data and whether statements were committed or rolled back.
3. Back up and prepare a reviewed repair/rollback plan with the actual target
   version. Fix bootstrap preconditions only after confirming the failed state.
4. Use CLI `force` only if the verified DB state matches that version; `force`
   changes migration bookkeeping and does not run/undo SQL.
5. Recheck state and apply remaining migrations after the repair.

There is no `make migrate-force` target. Do not guess “last good version,”
drop `schema_migrations`, or use a routine force command to suppress errors.

## Rollback

```bash
# On a reviewed/backup-backed target, rolls back exactly one version:
make migrate-down DB_URL="$DB_URL"
```

Rollback is not guaranteed to preserve every new field or succeed when new
data references the change. Test both success and deliberate refusal:

- 15 removes only the assignment created by that migration.
- 16 refuses when nested folders make its old constraint unsafe.
- 17 refuses when user-created permissions/menu items reference seeded data.
- 18 drops descriptions/constraint but retains menu rows and hierarchy.

Do not automatically down/up production after a deployment failure. Decide
whether an application rollback, forward fix or schema rollback is safe,
considering data loss and consumer compatibility.

## Creating and validating a migration

1. Choose the next unused version; do not modify an applied file.
2. Create paired files using the CLI:

   ```bash
   "$GO_TOOLS_BIN/migrate" create -ext sql -dir db/migrations -seq example_change
   ```

   `example_change` is illustrative, not an existing business feature.

3. Write the schema/data change and a safe down path, including guards where
   reversing would corrupt referenced data.
4. Update relevant SQL queries and regenerate sqlc if repository shapes change.
5. On an isolated PostgreSQL database, test up/down/up, expected failure cases,
   preserved data/audit and backward compatibility with consumers.
6. Review performance/locking on realistic data, then rehearse on staging
   before an approved deployment.

For large tables, assess locks and use staged changes/batched data work.
Concurrent indexes require a compatible non-transactional migration strategy;
do not assume every SQL operation can run inside one transaction.

## Deployment scope

The [Kubernetes example](k8s-deployment.yaml) is an example, not evidence that
the current deployment runs migrations safely. The user owns infrastructure;
this feature/documentation work does not modify it or auto-deploy services.

Coordinate migration, generated protobuf and consumers for a release. Record
backup/recovery procedure, rollback constraints, gRPC network protection and
real game asset/CSP checks separately from successful local API tests.
