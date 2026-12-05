DO $$
DECLARE
    system_module_id UUID;
    game_resource_id UUID;
    existing_module UUID;
    action_name TEXT;
BEGIN
    SELECT module_id INTO existing_module
    FROM modules
    WHERE name = 'System' AND deleted_at IS NULL
    LIMIT 1;

    IF existing_module IS NULL THEN
        INSERT INTO modules (name, description)
        VALUES ('System', 'IAM and administration')
        RETURNING module_id INTO system_module_id;
    ELSE
        system_module_id := existing_module;
    END IF;

    SELECT resource_id INTO game_resource_id
    FROM resources
    WHERE module_id = system_module_id AND name = 'Game Management' AND deleted_at IS NULL
    LIMIT 1;

    IF game_resource_id IS NULL THEN
        INSERT INTO resources (name, module_id)
        VALUES ('Game Management', system_module_id)
        RETURNING resource_id INTO game_resource_id;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM actions
        WHERE resource_id = game_resource_id
          AND request_type = 'VIEW'
          AND method = 'adminGames'
          AND deleted_at IS NULL
    ) THEN
        INSERT INTO actions (resource_id, name, request_type, url, method)
        VALUES (game_resource_id, 'View game management', 'VIEW', '/admin/games', 'adminGames');
    END IF;

    FOR action_name IN
        SELECT method_name
        FROM (VALUES
            ('adminGames'), ('adminGame'), ('createGame'),
            ('updateGame'), ('setGamePublication'), ('deleteGame')
        ) AS required(method_name)
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM actions
            WHERE resource_id = game_resource_id
              AND request_type = 'GRAPHQL'
              AND method = action_name
              AND deleted_at IS NULL
        ) THEN
            INSERT INTO actions (resource_id, name, request_type, url, method)
            VALUES (
                game_resource_id,
                CASE action_name
                    WHEN 'adminGames' THEN 'List admin games'
                    WHEN 'adminGame' THEN 'View admin game'
                    WHEN 'createGame' THEN 'Create game'
                    WHEN 'updateGame' THEN 'Update game'
                    WHEN 'setGamePublication' THEN 'Publish or hide game'
                    ELSE 'Delete game'
                END,
                'GRAPHQL',
                '/graphql',
                action_name
            );
        END IF;
    END LOOP;
END $$;
