-- name: CreateGame :one
INSERT INTO games (name, slug, summary, build_key, display_order, created_user_id, updated_user_id)
VALUES (sqlc.arg(name), sqlc.arg(slug), sqlc.arg(summary), sqlc.narg(build_key),
        sqlc.arg(display_order), sqlc.arg(actor_id), sqlc.arg(actor_id))
RETURNING *;

-- name: GetAdminGame :one
SELECT * FROM games
WHERE game_id = sqlc.arg(game_id) AND deleted_at IS NULL;

-- name: ListAdminGames :many
SELECT * FROM games
WHERE deleted_at IS NULL
  AND (sqlc.arg(p_status)::TEXT = '' OR status = sqlc.arg(p_status)::TEXT)
  AND POSITION(LOWER(sqlc.arg(p_search)::TEXT) IN LOWER(name)) > 0
ORDER BY display_order, slug
LIMIT sqlc.arg(p_limit) OFFSET sqlc.arg(p_offset)::BIGINT;

-- name: CountAdminGames :one
SELECT COUNT(*) FROM games
WHERE deleted_at IS NULL
  AND (sqlc.arg(p_status)::TEXT = '' OR status = sqlc.arg(p_status)::TEXT)
  AND POSITION(LOWER(sqlc.arg(p_search)::TEXT) IN LOWER(name)) > 0;

-- name: ListPublicGames :many
SELECT name, slug, summary, build_key
FROM games
WHERE deleted_at IS NULL AND status = 'PUBLISHED'
  AND POSITION(LOWER(sqlc.arg(p_search)::TEXT) IN LOWER(name)) > 0
ORDER BY display_order, slug
LIMIT sqlc.arg(p_limit) OFFSET sqlc.arg(p_offset)::BIGINT;

-- name: CountPublicGames :one
SELECT COUNT(*) FROM games
WHERE deleted_at IS NULL AND status = 'PUBLISHED'
  AND POSITION(LOWER(sqlc.arg(p_search)::TEXT) IN LOWER(name)) > 0;

-- name: GetPublicGame :one
SELECT name, slug, summary, build_key, mobile_supported
FROM games
WHERE slug = sqlc.arg(slug) AND deleted_at IS NULL AND status = 'PUBLISHED';

-- name: UpdateGame :one
UPDATE games
SET name = sqlc.arg(name), summary = sqlc.arg(summary), build_key = sqlc.narg(build_key),
    mobile_supported = sqlc.narg(mobile_supported), display_order = sqlc.arg(display_order),
    updated_at = NOW(), updated_user_id = sqlc.arg(actor_id), revision = revision + 1
WHERE game_id = sqlc.arg(game_id) AND revision = sqlc.arg(expected_revision) AND deleted_at IS NULL
RETURNING *;

-- name: SetGamePublication :one
UPDATE games
SET status = sqlc.arg(new_status), mobile_supported = sqlc.narg(mobile_supported),
    updated_at = NOW(), updated_user_id = sqlc.arg(actor_id), revision = revision + 1
WHERE game_id = sqlc.arg(game_id) AND revision = sqlc.arg(expected_revision)
  AND deleted_at IS NULL AND status <> sqlc.arg(new_status)
RETURNING *;

-- name: DeleteGame :one
UPDATE games
SET deleted_at = NOW(), deleted_user_id = sqlc.arg(actor_id),
    updated_at = NOW(), updated_user_id = sqlc.arg(actor_id), revision = revision + 1
WHERE game_id = sqlc.arg(game_id) AND revision = sqlc.arg(expected_revision) AND deleted_at IS NULL
RETURNING game_id;
