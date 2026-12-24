-- =============================================================================
-- ShipYard v0.5 — Enrichment Schema (0004_enrichment.sql)
-- =============================================================================
-- Incremental migration applied on top of 0003_knowledge.sql when
-- PRAGMA user_version < 4. Existing v1/v2/v3 data is preserved untouched.
--
-- Additions:
--   tags / object_tags -> flat labels attached to any Object (N:M)
--   goals              -> CTI Object type GOAL-NNN (statuses: active|achieved|archived)
--   comments           -> non-Object records COMMENT-NNN attached to any Object

-- -----------------------------------------------------------------------------
-- 1. Seed goal statuses and sequences
-- -----------------------------------------------------------------------------

INSERT INTO type_statuses (type, status) VALUES
    ('goal', 'active'),
    ('goal', 'achieved'),
    ('goal', 'archived');

INSERT INTO sequences (type, next_val) VALUES
    ('goal',    1),
    ('comment', 1);

-- -----------------------------------------------------------------------------
-- 2. Tags (plain labels over any Object)
-- -----------------------------------------------------------------------------

CREATE TABLE tags (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE object_tags (
    oid        TEXT NOT NULL,
    tag_id     TEXT NOT NULL,
    created_at TEXT NOT NULL,

    PRIMARY KEY (oid, tag_id),
    FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE CASCADE,
    FOREIGN KEY (tag_id) REFERENCES tags (id) ON DELETE CASCADE
);

CREATE INDEX idx_object_tags_tag ON object_tags (tag_id, oid);

-- -----------------------------------------------------------------------------
-- 3. Goal CTI object
-- -----------------------------------------------------------------------------

CREATE TABLE goals (
    oid  TEXT PRIMARY KEY,
    type TEXT NOT NULL DEFAULT 'goal' CHECK (type = 'goal'),

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

-- -----------------------------------------------------------------------------
-- 4. Comments (non-Object records tied to an Object)
-- -----------------------------------------------------------------------------

CREATE TABLE comments (
    id         TEXT PRIMARY KEY,
    key        TEXT NOT NULL UNIQUE,
    oid        TEXT NOT NULL,
    author     TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,

    FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE CASCADE,
    FOREIGN KEY (author) REFERENCES users (handle)
);

CREATE INDEX idx_comments_object ON comments (oid, created_at ASC, key ASC);
