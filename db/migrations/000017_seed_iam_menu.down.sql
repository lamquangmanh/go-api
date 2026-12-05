DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM permissions p JOIN actions a ON a.action_id = p.action_id
        WHERE a.created_user_id = '00000000-0000-4000-8000-000000000017' AND p.deleted_at IS NULL
    ) OR EXISTS (
        SELECT 1 FROM menu_items mi JOIN resources r ON r.resource_id = mi.resource_id
        WHERE r.created_user_id = '00000000-0000-4000-8000-000000000017'
          AND COALESCE(mi.created_user_id, '') <> '00000000-0000-4000-8000-000000000017'
          AND mi.deleted_at IS NULL
    ) THEN
        RAISE EXCEPTION 'cannot roll back IAM bootstrap while user-created menu items or permissions reference it';
    END IF;

    UPDATE menu_items SET deleted_at = NOW(), active = FALSE
    WHERE created_user_id = '00000000-0000-4000-8000-000000000017' AND deleted_at IS NULL;
    UPDATE resource_default_views SET deleted_at = NOW()
    WHERE updated_user_id = '00000000-0000-4000-8000-000000000017' AND deleted_at IS NULL;
    UPDATE actions SET deleted_at = NOW()
    WHERE created_user_id = '00000000-0000-4000-8000-000000000017' AND deleted_at IS NULL;
    UPDATE resources SET deleted_at = NOW()
    WHERE created_user_id = '00000000-0000-4000-8000-000000000017' AND deleted_at IS NULL;
END $$;
