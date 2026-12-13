-- =============================================================================
-- ShipYard v0.1 — Initial SQLite Schema (0001_init.sql)
-- =============================================================================
-- PRAGMAs por conexión (aplicar al abrir):
--   PRAGMA journal_mode = WAL;     -- Lecturas concurrentes sin bloquear
--   PRAGMA foreign_keys = ON;      -- Desactivado por defecto en SQLite
--   PRAGMA busy_timeout = 5000;    -- Espera breve ante contención
-- Todas las escrituras se ejecutan en una sola transacción BEGIN IMMEDIATE.

-- -----------------------------------------------------------------------------
-- 1. Identidad, secuencias y catálogo de estados por tipo
-- -----------------------------------------------------------------------------

CREATE TABLE users (
    handle       TEXT PRIMARY KEY,
    display_name TEXT,
    created_at   TEXT NOT NULL
);

CREATE TABLE sequences (
    type     TEXT PRIMARY KEY,
    next_val INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE type_statuses (
    type   TEXT NOT NULL,
    status TEXT NOT NULL,
    PRIMARY KEY (type, status)
);

-- -----------------------------------------------------------------------------
-- 2. Tabla base CTI (Class Table Inheritance / JOINED)
-- -----------------------------------------------------------------------------

CREATE TABLE objects (
    id          TEXT PRIMARY KEY,
    type        TEXT NOT NULL,
    key         TEXT NOT NULL UNIQUE,
    title       TEXT NOT NULL,
    namespace   TEXT,
    status      TEXT NOT NULL,
    release     TEXT,
    author      TEXT NOT NULL,
    assignee    TEXT,
    version     INTEGER NOT NULL DEFAULT 1,
    metadata    TEXT,
    archived_at TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,

    UNIQUE (id, type),
    FOREIGN KEY (type, status) REFERENCES type_statuses (type, status),
    FOREIGN KEY (author) REFERENCES users (handle),
    FOREIGN KEY (assignee) REFERENCES users (handle)
);

-- -----------------------------------------------------------------------------
-- 3. Tablas hijas tipadas
-- -----------------------------------------------------------------------------

CREATE TABLE projects (
    oid      TEXT PRIMARY KEY,
    type     TEXT NOT NULL DEFAULT 'project' CHECK (type = 'project'),
    slug     TEXT NOT NULL UNIQUE,
    repo_url TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE issues (
    oid        TEXT PRIMARY KEY,
    type       TEXT NOT NULL DEFAULT 'issue' CHECK (type = 'issue'),
    issue_type TEXT NOT NULL,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE tasks (
    oid          TEXT PRIMARY KEY,
    type         TEXT NOT NULL DEFAULT 'task' CHECK (type = 'task'),
    task_type    TEXT NOT NULL,
    external_ref TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE sprints (
    oid        TEXT PRIMARY KEY,
    type       TEXT NOT NULL DEFAULT 'sprint' CHECK (type = 'sprint'),
    goal       TEXT NOT NULL,
    acceptance TEXT,
    starts_at  TEXT,
    ends_at    TEXT,

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

-- -----------------------------------------------------------------------------
-- 4. Cuerpos versionados, enlaces direccionales y log general
-- -----------------------------------------------------------------------------

CREATE TABLE contents (
    id           TEXT PRIMARY KEY,
    oid          TEXT NOT NULL,
    version      INTEGER NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'markdown' CHECK (content_type IN ('markdown', 'json', 'text')),
    body         TEXT NOT NULL,
    author       TEXT NOT NULL,
    created_at   TEXT NOT NULL,

    UNIQUE (oid, version),
    FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE CASCADE,
    FOREIGN KEY (author) REFERENCES users (handle)
);

CREATE TABLE links (
    id         TEXT PRIMARY KEY,
    src_oid    TEXT NOT NULL,
    dst_oid    TEXT NOT NULL,
    link_type  TEXT NOT NULL CHECK (link_type IN ('links_to', 'blocks', 'duplicates', 'supersedes')),
    created_at TEXT NOT NULL,

    UNIQUE (src_oid, dst_oid, link_type),
    FOREIGN KEY (src_oid) REFERENCES objects (id) ON DELETE CASCADE,
    FOREIGN KEY (dst_oid) REFERENCES objects (id) ON DELETE CASCADE
);

CREATE TABLE activity_log (
    id         TEXT PRIMARY KEY,
    oid        TEXT,
    actor      TEXT NOT NULL,
    action     TEXT NOT NULL,
    field      TEXT,
    old_val    TEXT,
    new_val    TEXT,
    summary    TEXT,
    created_at TEXT NOT NULL,

    FOREIGN KEY (oid) REFERENCES objects (id) ON DELETE SET NULL,
    FOREIGN KEY (actor) REFERENCES users (handle)
);

-- -----------------------------------------------------------------------------
-- 5. Índices operativos y restricciones parciales
-- -----------------------------------------------------------------------------

CREATE INDEX idx_objects_type_status  ON objects (type, status) WHERE archived_at IS NULL;
CREATE INDEX idx_objects_assignee     ON objects (assignee)     WHERE archived_at IS NULL;
CREATE INDEX idx_objects_release      ON objects (release)      WHERE archived_at IS NULL;
CREATE INDEX idx_links_dst            ON links (dst_oid, link_type);
CREATE INDEX idx_activity_created     ON activity_log (created_at DESC);
CREATE INDEX idx_activity_oid         ON activity_log (oid, created_at DESC);

-- -----------------------------------------------------------------------------
-- 6. Datos semilla v0.1
-- -----------------------------------------------------------------------------

INSERT INTO type_statuses (type, status) VALUES
    -- Project
    ('project', 'active'),
    ('project', 'paused'),
    ('project', 'archived'),

    -- Issue
    ('issue', 'triage'),
    ('issue', 'open'),
    ('issue', 'in_progress'),
    ('issue', 'done'),
    ('issue', 'canceled'),

    -- Spec
    ('spec', 'draft'),
    ('spec', 'approved'),
    ('spec', 'in_progress'),
    ('spec', 'done'),
    ('spec', 'superseded'),

    -- Task
    ('task', 'open'),
    ('task', 'in_progress'),
    ('task', 'in_review'),
    ('task', 'done'),
    ('task', 'canceled'),

    -- Sprint
    ('sprint', 'planned'),
    ('sprint', 'active'),
    ('sprint', 'closed');

INSERT INTO sequences (type, next_val) VALUES
    ('project', 1),
    ('issue',   1),
    ('spec',    1),
    ('task',    1),
    ('sprint',  1);
