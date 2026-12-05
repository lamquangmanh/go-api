# go-api

gRPC business service for IAM/menu and game metadata, built with Go, PostgreSQL, sqlc, and Protocol Buffers.

## Core Features

- Auth/User/Role/Product/Module/Resource/Action/Permission/Menu/Game gRPC services
- Bcrypt password writes, role permission editor/replacement and reserved Administrator protections
- Saved default VIEW, menu invalidation, optional descriptions and atomic sibling reorder
- Public game catalog and admin lifecycle with immutable slug/revision checks
- gRPC health service + reflection enabled
- HTTP health endpoints (`/livez`, `/readyz`, `/healthz`)
- PostgreSQL persistence via `pgx` + `sqlc`
- Versioned DB migrations with `golang-migrate`

Current business: [biz overview](../biz/current.md). Three-service setup,
configuration, migration/bootstrap and smoke checklist:
[local runbook](../ai/context/local-development.md).
Real game assets/gameplay and deployment boundaries remain unverified.

## Local permission-menu test

Use an **empty, dedicated** PostgreSQL database for this walkthrough. Keep
`go-api`, `demo-bff`, `demo-fe`, and `protobuf` as sibling directories.
For Go, set up a workspace with the local generated module as described in
[development.md](docs/development.md#local-protobuf-development). The BFF
uses the local `protobuf` checkout's generated npm files. Prerequisites: Go
1.25+, Node 22, PostgreSQL, Redis, and the `golang-migrate` CLI
(`make migrate-tool-install`).

From `go-api/`, set `DB_URL` to your own test database and apply only the first
14 migrations:

```bash
export DB_URL='postgresql://postgres:postgres@localhost:5432/go_api_test?sslmode=disable'
GO_TOOLS_BIN="$(go env GOBIN)"
if [ -z "$GO_TOOLS_BIN" ]; then GO_TOOLS_BIN="$(go env GOPATH)/bin"; fi
"$GO_TOOLS_BIN/migrate" -path db/migrations -database "$DB_URL" up 14
psql "$DB_URL"
```

In the `psql` session, create the bootstrap user and enter a local test
password at the prompt:

```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
\prompt 'Local administrator password: ' admin_password
INSERT INTO users (user_name, email, password, status)
VALUES ('localadmin', 'lamquangmanh@gmail.com',
        crypt(:'admin_password', gen_salt('bf', 10)), 'ACTIVE');
\unset admin_password
\q
```

Then run `make migrate-up DB_URL="$DB_URL"`. Migration `000015` requires that
active email; it does not create or reset the user's password. For an existing
database, back it up and inspect migration state and data first; do not run the
empty-database commands above blindly. Rollback of `000017` refuses to proceed
when user-created permissions or menu items reference its seed. Rollback of
`000016` refuses nested folders. Rollback of `000015` removes only its own
administrator assignment.

Start Redis and PostgreSQL, then use three terminals:

```bash
# Terminal 1: go-api/
GOAPI_DB_HOST=localhost GOAPI_DB_PORT=5432 \
  GOAPI_DB_USER=postgres GOAPI_DB_PASSWORD=postgres GOAPI_DB_NAME=go_api_test \
  GOAPI_JWT_SECRET=local-only-change-me make run CONFIG=/dev/null

# Terminal 2: demo-bff/ (run yarn install first)
NODE_ENV=development PORT=4000 BE_GRPC_URL=localhost:5100 \
  BE_HTTP_URL=http://localhost:5101 REDIS_HOST=localhost REDIS_PORT=6379 \
  REDIS_PASS='' REDIS_DB=0 JWT_SECRET=local-only-change-me yarn start

# Terminal 3: demo-fe/ (run npm install first)
NEXT_PUBLIC_GRAPHQL_ENDPOINT=http://localhost:4000/graphql \
  NEXT_PUBLIC_WS_URL=ws://localhost:4000/ws npm run dev
```

Replace the example database credentials with yours; the JWT secrets must
match and the example secret is for local use only. The BFF currently allows
browser origin `http://localhost:3000`. Check `http://localhost:5101/healthz`
and `http://localhost:4000/healthz`, then sign in at
`http://localhost:3000/auth/login` with the bootstrap user.

In Roles, create a role under `System` and add `View Users` plus the `users`
GraphQL action on `Users Management`; in Users, create or edit a second user
and assign that role. Sign in as that user in another browser session: only
Users should appear. `/iam/roles` should redirect to 403. Remove the role's
VIEW permission while the user is signed in and reload or navigate: the user
should reach `/nothing`; grant it again and navigate to `/iam/users`. API
permissions are independent of VIEW, so grant the corresponding GraphQL
actions for operations the user should perform. Manage menu folders, resource
links, order and active state at `/iam/menus`; configure a resource's saved
default VIEW in its edit drawer.

The menu tree UI requires migrations through `000018`. On an existing
database, back up and inspect it before running
`make migrate-up DB_URL="$DB_URL"`; do not recreate its users. Migration 18
adds optional menu descriptions (maximum 500 characters); rolling it back
discards descriptions but retains the existing menu structure.
Restart go-api and the BFF after updating their contracts. The BFF uses the
local protobuf package; if Yarn still holds the old copy, run
`yarn upgrade @lamquangmanh/protobuf --offline --ignore-scripts` in `demo-bff/`.
Do not publish the package for this local workflow.

At `/iam/menus`, **Add Menu** opens a right-hand drawer for a parent name and
optional description. Expand a folder and use its **Add Menu** button to
choose a resource with a valid saved default VIEW. Drag handles reorder
parents or children within the same parent; Up/Down keys offer the same
operation. Each reorder sends the complete sibling set, including inactive
menus, and is saved atomically. Stale or invalid sets fail without partial
updates; reload before retrying. Reordering uses the `updateMenuItem`
GraphQL permission. Existing nested folders, edit/delete and active toggles
remain available.

The BFF verifies permissions on every protected GraphQL request. gRPC is an
internal service and does not enforce caller permissions; restrict it at the
network boundary. An old gRPC client updating a role must send the complete
permission list: an empty list revokes all permissions.

Local development with auto reload:

```bash
# from go-api/
make dev-install
make dev
```

Build:

```bash
make build
```

## Documentation

- [Docs Index](docs/index.md)
- [Quickstart](docs/quickstart.md)
- [Configuration](docs/configuration.md)
- [Development](docs/development.md)
- [CI/CD Workflow](docs/ci-cd.md)
- [Convention (DO/DON'T)](docs/convention.md)
- [gRPC Testing](docs/grpc-testing.md)
- [Testing](docs/testing.md)
- [API Examples](docs/api-examples.md)
- [Project Structure](docs/project-structure.md)
- [Migrations](docs/MIGRATIONS.md)
- [Kubernetes Deployment Example](docs/k8s-deployment.yaml)

## Proto Contracts

Proto contracts and generated Go code are maintained in the
[protobuf repository](https://github.com/lamquangmanh/protobuf).
