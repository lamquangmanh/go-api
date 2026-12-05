UPDATE user_roles
SET deleted_at = NOW()
WHERE role_id IN (
    SELECT role_id FROM roles
    WHERE LOWER(name) = 'administrator'
      AND deleted_at IS NULL
)
AND created_user_id = '00000000-0000-4000-8000-000000000015'
AND deleted_at IS NULL;
