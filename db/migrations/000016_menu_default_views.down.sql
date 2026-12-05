DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM menu_items WHERE parent_id IS NOT NULL AND resource_id IS NULL) THEN
        RAISE EXCEPTION 'cannot roll back menu defaults while nested folders exist';
    END IF;
END $$;

DROP TRIGGER deactivate_changed_default_view ON resource_default_views;
DROP FUNCTION deactivate_changed_default_view();
DROP TRIGGER deactivate_changed_menu_view ON actions;
DROP FUNCTION deactivate_changed_menu_view();
DROP TABLE resource_default_views;

ALTER TABLE menu_items DROP CONSTRAINT menu_items_root_folder_check;
ALTER TABLE menu_items ADD CONSTRAINT menu_items_parent_resource_check CHECK (
    (parent_id IS NULL AND resource_id IS NULL)
    OR (parent_id IS NOT NULL AND resource_id IS NOT NULL)
);
