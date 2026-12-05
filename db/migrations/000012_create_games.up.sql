CREATE TABLE games (
    game_id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            VARCHAR(120) NOT NULL,
    slug            VARCHAR(80) NOT NULL UNIQUE,
    summary         VARCHAR(500) NOT NULL DEFAULT '',
    build_key       VARCHAR(64),
    mobile_supported BOOLEAN,
    display_order   INTEGER NOT NULL DEFAULT 0,
    status          VARCHAR(16) NOT NULL DEFAULT 'DRAFT',
    revision        BIGINT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_user_id VARCHAR(255),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_user_id VARCHAR(255),
    deleted_at      TIMESTAMPTZ,
    deleted_user_id VARCHAR(255),
    CONSTRAINT games_name_check CHECK (name = BTRIM(name) AND CHAR_LENGTH(name) BETWEEN 1 AND 120),
    CONSTRAINT games_slug_check CHECK (slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'),
    CONSTRAINT games_build_key_check CHECK (build_key IS NULL OR build_key ~ '^[0-9a-f]{64}$'),
    CONSTRAINT games_display_order_check CHECK (display_order >= 0),
    CONSTRAINT games_status_check CHECK (status IN ('DRAFT', 'PUBLISHED')),
    CONSTRAINT games_revision_check CHECK (revision > 0),
    CONSTRAINT games_published_build_check CHECK (status <> 'PUBLISHED' OR (build_key IS NOT NULL AND mobile_supported IS NOT NULL))
);

CREATE INDEX idx_games_public_order ON games (display_order, slug)
    WHERE deleted_at IS NULL AND status = 'PUBLISHED';
CREATE INDEX idx_games_admin_order ON games (display_order, slug)
    WHERE deleted_at IS NULL;
