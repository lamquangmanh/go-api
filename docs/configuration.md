# Configuration

Runtime configuration is loaded from `configs/config.yml` and can be overridden by environment variables. Migration `DB_URL` is separate: make does not read it from this YAML or auto-load `.env`. See the [local runbook](../../ai/context/local-development.md).

## YAML config

```yaml
grpc:
  port: 5100

http:
  port: 5101

database:
  host: localhost
  port: 5432
  user: postgres
  password: postgres
  name: go_api
  ssl_mode: disable

logger:
  level: info
  format: json
```

## Override config path

```bash
make run CONFIG=/etc/go-api/config.yml
# For Air or the compiled binary:
GOAPI_CONFIG=/etc/go-api/config.yml make dev
```

## Environment variable override

```bash
GOAPI_GRPC_PORT=5100
GOAPI_HTTP_PORT=5101
GOAPI_DB_HOST=localhost
GOAPI_DB_PORT=5432
GOAPI_DB_USER=postgres
GOAPI_DB_PASSWORD=postgres
GOAPI_DB_NAME=go_api
GOAPI_DB_SSL_MODE=disable
GOAPI_LOGGER_LEVEL=info
GOAPI_LOGGER_FORMAT=json
```

Fallback aliases are also supported:
`DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSL_MODE`, `GRPC_PORT`, `HTTP_PORT`, `LOGGER_LEVEL`, `LOGGER_FORMAT`.

## Notes

- Environment variables have higher priority than YAML values.
- Empty env values do not overwrite nonempty YAML values; `CONFIG=/dev/null`
  with `make run` can be used for env-only configuration.
- Service can still start with env-only config when config file is missing.
- Set `GOAPI_JWT_SECRET` to match BFF `JWT_SECRET`. Login currently issues
  access/refresh tokens for 15 minutes/7 days; `GOAPI_JWT_EXPIRY_SECONDS`
  does not change those hardcoded login TTLs.
- `GOAPI_GAME_ASSET_ORIGIN` controls the validated game HTTPS origin.
  Default `https://assets.invalid` intentionally cannot publish real builds;
  requirements are in the [game spec](../../ai/tasks/webgame-platform/spec.md).

## Kubernetes secret example

```yaml
env:
  - name: GOAPI_DB_HOST
    value: postgres.default.svc.cluster.local
  - name: GOAPI_DB_PORT
    value: '5432'
  - name: GOAPI_DB_USER
    valueFrom:
      secretKeyRef:
        name: go-api-secrets
        key: db_user
  - name: GOAPI_DB_PASSWORD
    valueFrom:
      secretKeyRef:
        name: go-api-secrets
        key: db_password
  - name: GOAPI_DB_NAME
    value: go_api
```
