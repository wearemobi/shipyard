-- name: GetTaskByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, t.task_type, t.external_ref
FROM tasks t
JOIN objects o ON o.id = t.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: InsertTask :exec
INSERT INTO tasks (oid, task_type, external_ref)
VALUES (sqlc.arg('oid'), sqlc.arg('task_type'), sqlc.narg('external_ref'));

-- name: UpdateTask :execrows
UPDATE tasks
SET task_type = sqlc.arg('task_type'), external_ref = sqlc.narg('external_ref')
WHERE oid = sqlc.arg('oid');

-- name: ClaimTask :execrows
UPDATE objects
SET assignee   = sqlc.arg('assignee'),
    version    = version + 1,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('oid')
  AND type = 'task'
  AND assignee IS NULL;

-- name: ReleaseTask :execrows
UPDATE objects
SET assignee   = NULL,
    version    = version + 1,
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('oid')
  AND type = 'task';

-- name: ListTasks :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, t.task_type, t.external_ref
FROM tasks t
JOIN objects o ON o.id = t.oid
WHERE o.archived_at IS NULL
  AND (sqlc.narg('task_type') IS NULL OR t.task_type = sqlc.narg('task_type'))
  AND (sqlc.narg('object_type') IS NULL OR o.type = sqlc.narg('object_type'))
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
