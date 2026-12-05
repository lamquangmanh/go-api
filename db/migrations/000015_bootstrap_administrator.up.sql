DO $$
DECLARE
    admin_user_id UUID;
    admin_role_id UUID;
    system_module_id UUID;
BEGIN
    SELECT user_id INTO admin_user_id
    FROM users
    WHERE LOWER(email) = 'lamquangmanh@gmail.com'
      AND deleted_at IS NULL
      AND status = 'ACTIVE'
    LIMIT 1;

    IF admin_user_id IS NULL THEN
        RAISE EXCEPTION 'bootstrap administrator requires active user lamquangmanh@gmail.com';
    END IF;

    SELECT module_id INTO system_module_id
    FROM modules
    WHERE name = 'System' AND deleted_at IS NULL
    LIMIT 1;

    IF system_module_id IS NULL THEN
        INSERT INTO modules (name, description)
        VALUES ('System', 'IAM and administration')
        RETURNING module_id INTO system_module_id;
    END IF;

    SELECT role_id INTO admin_role_id
    FROM roles
    WHERE LOWER(name) = 'administrator'
      AND module_id = system_module_id
      AND deleted_at IS NULL
    LIMIT 1;

    IF admin_role_id IS NULL THEN
        INSERT INTO roles (name, description, module_id)
        VALUES ('Administrator', 'System administrator', system_module_id)
        RETURNING role_id INTO admin_role_id;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM user_roles
        WHERE user_id = admin_user_id
          AND role_id = admin_role_id
          AND deleted_at IS NULL
    ) THEN
        INSERT INTO user_roles (user_id, role_id, created_user_id)
        VALUES (admin_user_id, admin_role_id, '00000000-0000-4000-8000-000000000015');
    END IF;
END $$;
