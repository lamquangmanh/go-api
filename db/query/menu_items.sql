-- name: ListMenuItems :many
SELECT mi.menu_item_id, mi.parent_id, mi.name, mi.description, mi.icon, mi.resource_id,
       mi.menu_order, mi.active
FROM menu_items mi
WHERE mi.deleted_at IS NULL
ORDER BY mi.parent_id NULLS FIRST, mi.menu_order ASC, mi.menu_item_id;

-- name: GetMenuResourceViewAction :one
SELECT mi.menu_item_id, mi.name, mi.resource_id,
       a.action_id, a.url
FROM menu_items mi
JOIN resources r ON r.resource_id = mi.resource_id AND r.deleted_at IS NULL
JOIN resource_default_views rdv ON rdv.resource_id = r.resource_id AND rdv.deleted_at IS NULL
JOIN actions a ON a.action_id = rdv.action_id AND a.resource_id = r.resource_id
             AND a.request_type = 'VIEW'
             AND a.deleted_at IS NULL
             AND NULLIF(BTRIM(a.url), '') IS NOT NULL
WHERE mi.menu_item_id = $1
  AND mi.deleted_at IS NULL
  AND mi.active = TRUE
LIMIT 1;

-- name: GetResourceDefaultView :one
SELECT resource_id, action_id, updated_at, updated_user_id, deleted_at
FROM resource_default_views
WHERE resource_id = $1 AND deleted_at IS NULL;

-- name: SetResourceDefaultView :exec
INSERT INTO resource_default_views (resource_id, action_id, updated_user_id)
VALUES ($1, $2, $3)
ON CONFLICT (resource_id) DO UPDATE
SET action_id = EXCLUDED.action_id, updated_user_id = EXCLUDED.updated_user_id,
    updated_at = NOW(), deleted_at = NULL;

-- name: GetMenuItem :one
SELECT menu_item_id, parent_id, name, icon, resource_id, menu_order, active,
       created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id, description
FROM menu_items WHERE menu_item_id = $1 AND deleted_at IS NULL;

-- name: InsertMenuItem :one
INSERT INTO menu_items (parent_id, name, icon, resource_id, menu_order, active, created_user_id, updated_user_id, description)
VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8)
RETURNING menu_item_id, parent_id, name, icon, resource_id, menu_order, active,
          created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id, description;

-- name: UpdateMenuItem :one
UPDATE menu_items
SET parent_id = $2, name = $3, icon = $4, resource_id = $5, menu_order = $6,
    active = $7, updated_at = NOW(), updated_user_id = $8, description = $9
WHERE menu_item_id = $1 AND deleted_at IS NULL
RETURNING menu_item_id, parent_id, name, icon, resource_id, menu_order, active,
          created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id, description;

-- name: HasMenuChildren :one
SELECT EXISTS(SELECT 1 FROM menu_items WHERE parent_id = $1 AND deleted_at IS NULL)::BOOLEAN;

-- name: DeleteMenuItemTree :execrows
WITH RECURSIVE tree AS (
    SELECT mi.menu_item_id FROM menu_items mi WHERE mi.menu_item_id = $1 AND mi.deleted_at IS NULL
    UNION
    SELECT child.menu_item_id FROM menu_items child
    JOIN tree ON child.parent_id = tree.menu_item_id
    WHERE child.deleted_at IS NULL
)
UPDATE menu_items mi SET deleted_at = NOW(), deleted_user_id = $2, active = FALSE
WHERE mi.menu_item_id IN (SELECT tree.menu_item_id FROM tree);

-- name: LockMenuSiblings :many
SELECT menu_item_id FROM menu_items
WHERE parent_id IS NOT DISTINCT FROM sqlc.narg(parent_id)::UUID
  AND deleted_at IS NULL
ORDER BY menu_item_id
FOR UPDATE;

-- name: UpdateMenuOrder :exec
UPDATE menu_items
SET menu_order = $2, updated_at = NOW(), updated_user_id = $3
WHERE menu_item_id = $1 AND deleted_at IS NULL;
