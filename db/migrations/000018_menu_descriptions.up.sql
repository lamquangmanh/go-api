ALTER TABLE menu_items ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE menu_items ADD CONSTRAINT menu_items_description_length
    CHECK (char_length(description) <= 500);
