CREATE TABLE menu_items (
    menu_item_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id UUID,
    name VARCHAR(100) NOT NULL,
    icon VARCHAR(255),
    resource_id UUID,
    menu_order INTEGER NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_user_id VARCHAR(255),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_user_id VARCHAR(255),
    deleted_at TIMESTAMPTZ,
    deleted_user_id VARCHAR(255),
    CONSTRAINT menu_items_parent_fk FOREIGN KEY(parent_id) REFERENCES menu_items(menu_item_id) ON DELETE CASCADE,
    CONSTRAINT menu_items_resource_fk FOREIGN KEY(resource_id) REFERENCES resources(resource_id) ON DELETE SET NULL,
    CONSTRAINT menu_items_order_check CHECK (menu_order >= 0),
    CONSTRAINT menu_items_parent_resource_check CHECK (
        (parent_id IS NULL AND resource_id IS NULL)
        OR (parent_id IS NOT NULL AND resource_id IS NOT NULL)
    )
);

CREATE INDEX idx_menu_items_parent_order ON menu_items(parent_id, menu_order);
CREATE INDEX idx_menu_items_resource ON menu_items(resource_id);
CREATE INDEX idx_menu_items_deleted_at ON menu_items(deleted_at);
