CREATE TABLE resource_default_views (
    resource_id UUID PRIMARY KEY REFERENCES resources(resource_id),
    action_id UUID REFERENCES actions(action_id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_user_id VARCHAR(255),
    deleted_at TIMESTAMPTZ
);

ALTER TABLE menu_items DROP CONSTRAINT menu_items_parent_resource_check;
ALTER TABLE menu_items ADD CONSTRAINT menu_items_root_folder_check
    CHECK (parent_id IS NOT NULL OR resource_id IS NULL);

CREATE FUNCTION deactivate_changed_menu_view() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.resource_id IS DISTINCT FROM NEW.resource_id
       OR OLD.request_type IS DISTINCT FROM NEW.request_type
       OR OLD.url IS DISTINCT FROM NEW.url
       OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at THEN
        UPDATE menu_items SET active = FALSE, updated_at = NOW()
        WHERE deleted_at IS NULL AND resource_id IN (
            SELECT resource_id FROM resource_default_views
            WHERE action_id = OLD.action_id AND deleted_at IS NULL
        );
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER deactivate_changed_menu_view
AFTER UPDATE OF resource_id, request_type, url, deleted_at ON actions
FOR EACH ROW EXECUTE FUNCTION deactivate_changed_menu_view();

CREATE FUNCTION deactivate_changed_default_view() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.action_id IS DISTINCT FROM NEW.action_id
       OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at THEN
        UPDATE menu_items SET active = FALSE, updated_at = NOW()
        WHERE resource_id = NEW.resource_id AND deleted_at IS NULL;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER deactivate_changed_default_view
AFTER UPDATE OF action_id, deleted_at ON resource_default_views
FOR EACH ROW EXECUTE FUNCTION deactivate_changed_default_view();
