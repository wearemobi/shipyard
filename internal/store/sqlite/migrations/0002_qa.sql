-- =============================================================================
-- ShipYard v0.3 — QA Schema (0002_qa.sql)
-- =============================================================================
-- Incremental migration applied on top of 0001_init.sql when
-- PRAGMA user_version < 2. Existing v1 data is preserved untouched.
--
-- CTI objects:
--   testcases  -> objects (mode: automated | manual)
--   testsuites -> objects
--   testsuite_cases -> ordered membership between suites and cases
--
-- Execution records (not Objects):
--   testruns        -> readable TESTRUN-NNN key via sequences
--   testrun_results -> per-case outcome of a run

-- -----------------------------------------------------------------------------
-- 1. Seed QA statuses and sequences
-- -----------------------------------------------------------------------------

INSERT INTO type_statuses (type, status) VALUES
    -- Testcase
    ('testcase', 'draft'),
    ('testcase', 'approved'),
    ('testcase', 'deprecated'),

    -- Testsuite
    ('testsuite', 'draft'),
    ('testsuite', 'approved'),
    ('testsuite', 'archived');

INSERT INTO sequences (type, next_val) VALUES
    ('testcase',  1),
    ('testsuite', 1),
    ('testrun',   1);

-- -----------------------------------------------------------------------------
-- 2. CTI tables for QA objects
-- -----------------------------------------------------------------------------

CREATE TABLE testcases (
    oid  TEXT PRIMARY KEY,
    type TEXT NOT NULL DEFAULT 'testcase' CHECK (type = 'testcase'),
    mode TEXT NOT NULL CHECK (mode IN ('automated', 'manual')),

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE testsuites (
    oid  TEXT PRIMARY KEY,
    type TEXT NOT NULL DEFAULT 'testsuite' CHECK (type = 'testsuite'),

    FOREIGN KEY (oid, type) REFERENCES objects (id, type) ON DELETE CASCADE
);

CREATE TABLE testsuite_cases (
    suite_oid TEXT NOT NULL,
    case_oid  TEXT NOT NULL,
    position  INTEGER NOT NULL DEFAULT 0,

    PRIMARY KEY (suite_oid, case_oid),
    FOREIGN KEY (suite_oid) REFERENCES testsuites (oid) ON DELETE CASCADE,
    FOREIGN KEY (case_oid) REFERENCES testcases (oid) ON DELETE CASCADE
);

-- -----------------------------------------------------------------------------
-- 3. Execution records
-- -----------------------------------------------------------------------------

CREATE TABLE testruns (
    id           TEXT PRIMARY KEY,
    key          TEXT NOT NULL UNIQUE,
    title        TEXT NOT NULL,
    suite_oid    TEXT,
    sprint_oid   TEXT,
    release      TEXT,
    commit_sha   TEXT,
    status       TEXT NOT NULL CHECK (status IN ('running', 'passed', 'failed', 'aborted')),
    executor     TEXT NOT NULL,
    verdict      TEXT,
    notes        TEXT,
    created_at   TEXT NOT NULL,
    completed_at TEXT,

    FOREIGN KEY (suite_oid) REFERENCES testsuites (oid),
    FOREIGN KEY (sprint_oid) REFERENCES sprints (oid),
    FOREIGN KEY (executor) REFERENCES users (handle)
);

CREATE TABLE testrun_results (
    id         TEXT PRIMARY KEY,
    run_id     TEXT NOT NULL,
    case_oid   TEXT NOT NULL,
    status     TEXT NOT NULL CHECK (status IN ('pass', 'fail', 'skip')),
    notes      TEXT,
    created_at TEXT NOT NULL,

    UNIQUE (run_id, case_oid),
    FOREIGN KEY (run_id) REFERENCES testruns (id) ON DELETE CASCADE,
    FOREIGN KEY (case_oid) REFERENCES testcases (oid) ON DELETE CASCADE
);

-- -----------------------------------------------------------------------------
-- 4. QA indexes
-- -----------------------------------------------------------------------------

CREATE INDEX idx_testruns_sprint  ON testruns (sprint_oid, created_at DESC);
CREATE INDEX idx_testruns_release ON testruns (release, created_at DESC);
CREATE INDEX idx_testrun_results_run ON testrun_results (run_id);
