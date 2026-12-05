-- name: InsertPermission :one
INSERT INTO permissions (role_id, resource_id, action_id, created_user_id, updated_user_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING permission_id, role_id, resource_id, action_id, created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id;

-- name: GetPermission :one
SELECT permission_id, role_id, resource_id, action_id, created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id
FROM permissions
WHERE permission_id = $1 AND deleted_at IS NULL;

-- name: UpdatePermission :one
UPDATE permissions
SET role_id = $2, resource_id = $3, action_id = $4, updated_at = NOW(), updated_user_id = $5
WHERE permission_id = $1 AND deleted_at IS NULL
RETURNING permission_id, role_id, resource_id, action_id, created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id;

-- name: DeletePermission :one
UPDATE permissions
SET deleted_at = NOW(), deleted_user_id = $2
WHERE permission_id = $1 AND deleted_at IS NULL
RETURNING permission_id;

-- name: ListPermissions :many
SELECT permission_id, role_id, resource_id, action_id, created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id
FROM permissions
WHERE deleted_at IS NULL
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountPermissions :one
SELECT COUNT(*) FROM permissions WHERE deleted_at IS NULL;

-- name: ListPermissionsByRole :many
SELECT permission_id, role_id, resource_id, action_id, created_at, created_user_id, updated_at, updated_user_id, deleted_at, deleted_user_id
FROM permissions
WHERE role_id = $1 AND deleted_at IS NULL
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListEffectiveActionsByUser :many
WITH administrator AS (
    SELECT EXISTS (
        SELECT 1
        FROM user_roles ur
        JOIN users u ON u.user_id = ur.user_id AND u.deleted_at IS NULL AND u.status = 'ACTIVE'
        JOIN roles r ON r.role_id = ur.role_id
        WHERE ur.user_id = $1
          AND ur.deleted_at IS NULL
          AND r.deleted_at IS NULL
          AND LOWER(r.name) = 'administrator'
    ) AS is_administrator
),
explicit_permissions AS (
    SELECT DISTINCT a.action_id, a.resource_id, a.name, a.request_type, a.url, a.method
    FROM users u
    JOIN user_roles ur ON ur.user_id = u.user_id AND ur.deleted_at IS NULL
    JOIN roles r ON r.role_id = ur.role_id AND r.deleted_at IS NULL
    JOIN modules role_module ON role_module.module_id = r.module_id AND role_module.deleted_at IS NULL
    LEFT JOIN products role_product ON role_product.product_id = role_module.product_id
    JOIN permissions p ON p.role_id = r.role_id AND p.deleted_at IS NULL
    JOIN resources resource ON resource.resource_id = p.resource_id AND resource.deleted_at IS NULL
    JOIN modules resource_module ON resource_module.module_id = resource.module_id AND resource_module.deleted_at IS NULL
    LEFT JOIN products resource_product ON resource_product.product_id = resource_module.product_id
    JOIN actions a ON a.action_id = p.action_id AND a.resource_id = resource.resource_id AND a.deleted_at IS NULL
    CROSS JOIN administrator admin
    WHERE u.user_id = $1 AND u.deleted_at IS NULL AND u.status = 'ACTIVE'
      AND NOT admin.is_administrator
      AND (role_module.product_id IS NULL OR role_product.deleted_at IS NULL)
      AND (resource_module.product_id IS NULL OR resource_product.deleted_at IS NULL)
),
administrator_permissions AS (
    SELECT DISTINCT a.action_id, a.resource_id, a.name, a.request_type, a.url, a.method
    FROM actions a
    JOIN resources r ON r.resource_id = a.resource_id AND r.deleted_at IS NULL
    CROSS JOIN administrator admin
    WHERE admin.is_administrator
      AND a.deleted_at IS NULL
)
SELECT * FROM explicit_permissions
UNION
SELECT * FROM administrator_permissions
ORDER BY action_id;

-- name: IsAdministratorByUser :one
SELECT EXISTS (
    SELECT 1
    FROM user_roles ur
    JOIN users u ON u.user_id = ur.user_id AND u.deleted_at IS NULL AND u.status = 'ACTIVE'
    JOIN roles r ON r.role_id = ur.role_id
    WHERE ur.user_id = $1
      AND ur.deleted_at IS NULL
      AND r.deleted_at IS NULL
      AND LOWER(r.name) = 'administrator'
)::BOOLEAN;
