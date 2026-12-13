-- name: GetSprintByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, s.goal, s.acceptance, s.starts_at, s.ends_at
FROM sprints s
JOIN objects o ON o.id = s.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: ListSprints :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, s.goal, s.acceptance, s.starts_at, s.ends_at
FROM sprints s
JOIN objects o ON o.id = s.oid
WHERE o.archived_at IS NULL
ORDER BY o.key ASC;

-- name: InsertSprint :exec
INSERT INTO sprints (oid, goal, acceptance, starts_at, ends_at)
VALUES (sqlc.arg('oid'), sqlc.arg('goal'), sqlc.narg('acceptance'),
        sqlc.narg('starts_at'), sqlc.narg('ends_at'));

-- name: UpdateSprint :execrows
UPDATE sprints
SET goal       = sqlc.arg('goal'),
    acceptance = sqlc.narg('acceptance'),
    starts_at  = sqlc.narg('starts_at'),
    ends_at    = sqlc.narg('ends_at')
WHERE oid = sqlc.arg('oid');
