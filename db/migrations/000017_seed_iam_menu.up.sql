DO $$
DECLARE
    system_module UUID;
    root_id UUID := md5('permission-menu:root')::UUID;
    resource_id UUID;
    view_id UUID;
    item RECORD;
    field_name TEXT;
BEGIN
    SELECT module_id INTO system_module FROM modules
    WHERE name = 'System' AND deleted_at IS NULL ORDER BY created_at LIMIT 1;
    IF system_module IS NULL THEN
        RAISE EXCEPTION 'System module is required for IAM menu bootstrap';
    END IF;

    INSERT INTO menu_items (menu_item_id, name, icon, menu_order, active, created_user_id, updated_user_id)
    VALUES (root_id, 'IAM', 'ri-settings-4-line', 10, TRUE, '00000000-0000-4000-8000-000000000017', '00000000-0000-4000-8000-000000000017')
    ON CONFLICT (menu_item_id) DO UPDATE SET deleted_at = NULL, active = TRUE
    WHERE menu_items.created_user_id = '00000000-0000-4000-8000-000000000017' AND menu_items.deleted_at IS NOT NULL;

    FOR item IN SELECT * FROM (VALUES
        ('Users', '/iam/users', 'ri-user-settings-line', 10, ARRAY['users','user','createUser','updateUser','deleteUser','changePassword']),
        ('Roles', '/iam/roles', 'ri-lock-line', 20, ARRAY['roles','role','createRole','updateRole','deleteRole']),
        ('Resources', '/iam/resources', 'ri-database-line', 30, ARRAY['resources','resource','createResource','updateResource','deleteResource','actions','action','resourceDefaultView','setResourceDefaultView']),
        ('Modules', '/iam/modules', 'ri-function-line', 40, ARRAY['modules','module','createModule','updateModule','deleteModule']),
        ('Products', '/iam/products', 'ri-product-hunt-line', 50, ARRAY['products','product','createProduct','updateProduct','deleteProduct']),
        ('Menus', '/iam/menus', 'ri-menu-line', 60, ARRAY['menuItems','createMenuItem','updateMenuItem','deleteMenuItem'])
    ) AS config(name, url, icon, sort_order, fields)
    LOOP
        resource_id := md5('permission-menu:resource:' || item.name)::UUID;
        view_id := md5('permission-menu:view:' || item.name)::UUID;
        INSERT INTO resources (resource_id, name, module_id, created_user_id, updated_user_id)
        VALUES (resource_id, item.name || ' Management', system_module, '00000000-0000-4000-8000-000000000017', '00000000-0000-4000-8000-000000000017')
        ON CONFLICT ON CONSTRAINT resources_pkey DO UPDATE SET deleted_at = NULL
        WHERE resources.created_user_id = '00000000-0000-4000-8000-000000000017' AND resources.deleted_at IS NOT NULL;
        INSERT INTO actions (action_id, resource_id, name, request_type, url, method, created_user_id, updated_user_id)
        VALUES (view_id, resource_id, 'View ' || item.name, 'VIEW', item.url, 'GET', '00000000-0000-4000-8000-000000000017', '00000000-0000-4000-8000-000000000017')
        ON CONFLICT (action_id) DO UPDATE SET deleted_at = NULL
        WHERE actions.created_user_id = '00000000-0000-4000-8000-000000000017' AND actions.deleted_at IS NOT NULL;
        INSERT INTO resource_default_views (resource_id, action_id, updated_user_id)
        VALUES (resource_id, view_id, '00000000-0000-4000-8000-000000000017')
        ON CONFLICT ON CONSTRAINT resource_default_views_pkey DO UPDATE SET action_id = EXCLUDED.action_id, deleted_at = NULL
        WHERE resource_default_views.updated_user_id = '00000000-0000-4000-8000-000000000017' AND resource_default_views.deleted_at IS NOT NULL;
        INSERT INTO menu_items (menu_item_id, parent_id, name, icon, resource_id, menu_order, active, created_user_id, updated_user_id)
        VALUES (md5('permission-menu:item:' || item.name)::UUID, root_id, item.name, item.icon, resource_id, item.sort_order, TRUE, '00000000-0000-4000-8000-000000000017', '00000000-0000-4000-8000-000000000017')
        ON CONFLICT (menu_item_id) DO UPDATE SET deleted_at = NULL, active = TRUE
        WHERE menu_items.created_user_id = '00000000-0000-4000-8000-000000000017' AND menu_items.deleted_at IS NOT NULL;
        FOREACH field_name IN ARRAY item.fields LOOP
            INSERT INTO actions (action_id, resource_id, name, request_type, url, method, created_user_id, updated_user_id)
            VALUES (md5('permission-menu:graphql:' || field_name)::UUID, resource_id, field_name, 'GRAPHQL', '/graphql', field_name, '00000000-0000-4000-8000-000000000017', '00000000-0000-4000-8000-000000000017')
            ON CONFLICT (action_id) DO UPDATE SET deleted_at = NULL
            WHERE actions.created_user_id = '00000000-0000-4000-8000-000000000017' AND actions.deleted_at IS NOT NULL;
        END LOOP;
    END LOOP;
END $$;
