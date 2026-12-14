-- =============================================================================
-- ShipYard v0.4 — Knowledge Schema (0003_knowledge.sql)
-- =============================================================================
-- Incremental migration applied on top of 0002_qa.sql when
-- PRAGMA user_version < 3. Existing v1/v2 data is preserved untouched.
--
-- CTI objects:
--   wikis    -> objects (slug unique)
--   skills   -> objects (slug unique)
--   profiles -> objects (slug unique, role)
--   memories -> objects (scope)
--
-- Associations:
--   profile_skills -> ordered membership between profiles and skills

-- -----------------------------------------------------------------------------
-- 1. Seed knowledge statuses and sequences
-- -----------------------------------------------------------------------------

INSERT INTO type_statuses (type, status) VALUES
    -- Wiki
    ('wiki', 'draft'),
    ('wiki', 'published'),
    ('wiki', 'archived'),

    -- Skill
    ('skill', 'draft'),
    ('skill', 'active'),
    ('skill', 'deprecated'),

    -- Profile
    ('profile', 'draft'),
    ('profile', 'active'),
    ('profile', 'archived'),

    -- Memory
    ('memory', 'active'),
    ('memory', 'superseded'),
    ('memory', 'archived');

INSERT INTO sequences (type, next_val) VALUES
    ('wiki',    1),
    ('skill',   1),
    ('profile', 1),
    ('memory',  1);

-- -----------------------------------------------------------------------------
-- 2. CTI tables for knowledge objects
-- -----------------------------------------------------------------------------

CREATE TABLE wikis (
    oid  TEXT PRIMARY KEY,
    type TEXT NOT NULL DEFAULT 'wiki' CHECK (type = 'wiki'),
    slug TEXT NOT NULL UNIQUE,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE skills (
    oid  TEXT PRIMARY KEY,
    type TEXT NOT NULL DEFAULT 'skill' CHECK (type = 'skill'),
    slug TEXT NOT NULL UNIQUE,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE profiles (
    oid  TEXT PRIMARY KEY,
    type TEXT NOT NULL DEFAULT 'profile' CHECK (type = 'profile'),
    slug TEXT NOT NULL UNIQUE,
    role TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE profile_skills (
    profile_oid TEXT NOT NULL,
    skill_oid   TEXT NOT NULL,
    position    INTEGER NOT NULL DEFAULT 0,

    PRIMARY KEY (profile_oid, skill_oid),
    FOREIGN KEY (profile_oid) REFERENCES profiles (oid) ON DELETE CASCADE,
    FOREIGN KEY (skill_oid) REFERENCES skills (oid) ON DELETE CASCADE
);

CREATE TABLE memories (
    oid   TEXT PRIMARY KEY,
    type  TEXT NOT NULL DEFAULT 'memory' CHECK (type = 'memory'),
    scope TEXT NOT NULL DEFAULT 'workspace',

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

-- -----------------------------------------------------------------------------
-- 3. Knowledge indexes
-- -----------------------------------------------------------------------------

CREATE INDEX idx_profile_skills_profile ON profile_skills (profile_oid, position ASC);
