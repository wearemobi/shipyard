-- name: GetTestcaseByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, t.mode
FROM testcases t
JOIN objects o ON o.id = t.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: ListTestcases :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, t.mode
FROM testcases t
JOIN objects o ON o.id = t.oid
WHERE o.archived_at IS NULL
  AND (sqlc.narg('status') IS NULL OR o.status = sqlc.narg('status'))
  AND (sqlc.narg('namespace') IS NULL OR o.namespace = sqlc.narg('namespace'))
  AND (sqlc.narg('release') IS NULL OR o.release = sqlc.narg('release'))
  AND (sqlc.narg('assignee') IS NULL OR o.assignee = sqlc.narg('assignee'))
  AND (sqlc.narg('project_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = o.id
          AND l.dst_oid = sqlc.narg('project_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('sprint_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = o.id
          AND l.dst_oid = sqlc.narg('sprint_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('tag') IS NULL OR EXISTS (
        SELECT 1 FROM object_tags ot
        JOIN tags t ON t.id = ot.tag_id
        WHERE ot.oid = o.id AND t.name = sqlc.narg('tag')
  ))
  AND (sqlc.narg('mode') IS NULL OR t.mode = sqlc.narg('mode'));

-- name: InsertTestcase :exec
INSERT INTO testcases (oid, mode)
VALUES (sqlc.arg('oid'), sqlc.arg('mode'));

-- name: UpdateTestcase :execrows
UPDATE testcases
SET mode = sqlc.arg('mode')
WHERE oid = sqlc.arg('oid');

-- name: GetTestsuiteByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at
FROM testsuites s
JOIN objects o ON o.id = s.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: ListTestsuites :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at
FROM testsuites s
JOIN objects o ON o.id = s.oid
WHERE o.archived_at IS NULL
  AND (sqlc.narg('status') IS NULL OR o.status = sqlc.narg('status'))
  AND (sqlc.narg('namespace') IS NULL OR o.namespace = sqlc.narg('namespace'))
  AND (sqlc.narg('release') IS NULL OR o.release = sqlc.narg('release'))
  AND (sqlc.narg('assignee') IS NULL OR o.assignee = sqlc.narg('assignee'))
  AND (sqlc.narg('project_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = o.id
          AND l.dst_oid = sqlc.narg('project_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('sprint_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = o.id
          AND l.dst_oid = sqlc.narg('sprint_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('tag') IS NULL OR EXISTS (
        SELECT 1 FROM object_tags ot
        JOIN tags t ON t.id = ot.tag_id
        WHERE ot.oid = o.id AND t.name = sqlc.narg('tag')
  ));

-- name: InsertTestsuite :exec
INSERT INTO testsuites (oid)
VALUES (sqlc.arg('oid'));

-- name: AddSuiteCase :exec
INSERT INTO testsuite_cases (suite_oid, case_oid, position)
VALUES (sqlc.arg('suite_oid'), sqlc.arg('case_oid'), sqlc.arg('position'));

-- name: RemoveSuiteCase :execrows
DELETE FROM testsuite_cases
WHERE suite_oid = sqlc.arg('suite_oid') AND case_oid = sqlc.arg('case_oid');

-- name: GetNextSuiteCasePosition :one
SELECT COALESCE(MAX(position), -1) + 1 AS next_position
FROM testsuite_cases
WHERE suite_oid = sqlc.arg('suite_oid');

-- name: ListSuiteCases :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, t.mode, sc.position
FROM testsuite_cases sc
JOIN objects o ON o.id = sc.case_oid
JOIN testcases t ON t.oid = sc.case_oid
WHERE sc.suite_oid = sqlc.arg('suite_oid')
ORDER BY sc.position ASC, o.key ASC;

-- name: InsertTestrun :exec
INSERT INTO testruns (
    id, key, title, suite_oid, sprint_oid, release, commit_sha,
    status, executor, verdict, notes, created_at, completed_at
) VALUES (
    sqlc.arg('id'), sqlc.arg('key'), sqlc.arg('title'),
    sqlc.narg('suite_oid'), sqlc.narg('sprint_oid'), sqlc.narg('release'),
    sqlc.narg('commit_sha'), sqlc.arg('status'), sqlc.arg('executor'),
    sqlc.narg('verdict'), sqlc.narg('notes'), sqlc.arg('created_at'),
    sqlc.narg('completed_at')
);

-- name: UpdateTestrun :execrows
UPDATE testruns
SET title        = sqlc.arg('title'),
    suite_oid    = sqlc.narg('suite_oid'),
    sprint_oid   = sqlc.narg('sprint_oid'),
    release      = sqlc.narg('release'),
    commit_sha   = sqlc.narg('commit_sha'),
    status       = sqlc.arg('status'),
    verdict      = sqlc.narg('verdict'),
    notes        = sqlc.narg('notes'),
    completed_at = sqlc.narg('completed_at')
WHERE id = sqlc.arg('id');

-- name: GetTestrunByKey :one
SELECT id, key, title, suite_oid, sprint_oid, release, commit_sha,
       status, executor, verdict, notes, created_at, completed_at
FROM testruns
WHERE key = sqlc.arg('key')
LIMIT 1;

-- name: ListTestruns :many
SELECT id, key, title, suite_oid, sprint_oid, release, commit_sha,
       status, executor, verdict, notes, created_at, completed_at
FROM testruns
WHERE (sqlc.narg('suite_oid') IS NULL OR suite_oid = sqlc.narg('suite_oid'))
  AND (sqlc.narg('sprint_oid') IS NULL OR sprint_oid = sqlc.narg('sprint_oid'))
  AND (sqlc.narg('release') IS NULL OR release = sqlc.narg('release'))
  AND (sqlc.narg('status') IS NULL OR status = sqlc.narg('status'))
ORDER BY created_at DESC, key DESC;

-- name: UpsertTestrunResult :exec
INSERT INTO testrun_results (id, run_id, case_oid, status, notes, created_at)
VALUES (
    sqlc.arg('id'), sqlc.arg('run_id'), sqlc.arg('case_oid'),
    sqlc.arg('status'), sqlc.narg('notes'), sqlc.arg('created_at')
)
ON CONFLICT (run_id, case_oid) DO UPDATE SET
    status = excluded.status,
    notes  = excluded.notes;

-- name: ListTestrunResults :many
SELECT r.id, r.run_id, r.case_oid, r.status, r.notes, r.created_at,
       o.key AS case_key, o.title AS case_title
FROM testrun_results r
JOIN objects o ON o.id = r.case_oid
WHERE r.run_id = sqlc.arg('run_id')
ORDER BY o.key ASC;
