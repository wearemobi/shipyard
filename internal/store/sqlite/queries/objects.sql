-- name: IsValidStatus :one
SELECT EXISTS (
    SELECT 1 FROM type_statuses
    WHERE type = sqlc.arg('object_type') AND status = sqlc.arg('status')
) AS valid;

-- name: ListValidStatuses :many
SELECT status
FROM type_statuses
WHERE type = sqlc.arg('type')
ORDER BY rowid;

-- name: GetObjectByID :one
SELECT id, type, key, title, namespace, status, release, author, assignee,
       version, metadata, archived_at, created_at, updated_at
FROM objects
WHERE id = sqlc.arg('id')
LIMIT 1;

-- name: GetObjectByKey :one
SELECT id, type, key, title, namespace, status, release, author, assignee,
       version, metadata, archived_at, created_at, updated_at
FROM objects
WHERE key = sqlc.arg('key')
LIMIT 1;

-- name: InsertObject :exec
INSERT INTO objects (
    id, type, key, title, namespace, status, release, author, assignee,
    version, metadata, archived_at, created_at, updated_at
) VALUES (
    sqlc.arg('id'), sqlc.arg('object_type'), sqlc.arg('object_key'), sqlc.arg('title'),
    sqlc.narg('namespace'), sqlc.arg('status'), sqlc.narg('release'), sqlc.arg('author'),
    sqlc.narg('assignee'), sqlc.arg('version'), sqlc.narg('metadata'), sqlc.narg('archived_at'),
    sqlc.arg('created_at'), sqlc.arg('updated_at')
);

-- name: UpdateObject :execrows
UPDATE objects
SET title       = sqlc.arg('title'),
    namespace   = sqlc.narg('namespace'),
    status      = sqlc.arg('status'),
    release     = sqlc.narg('release'),
    assignee    = sqlc.narg('assignee'),
    metadata    = sqlc.narg('metadata'),
    archived_at = sqlc.narg('archived_at'),
    version     = version + 1,
    updated_at  = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND version = sqlc.arg('expected_version');

-- name: BumpSequence :one
UPDATE sequences
SET next_val = next_val + 1
WHERE type = sqlc.arg('object_type')
RETURNING next_val - 1 AS sequence_value;

-- name: ListObjects :many
SELECT id, type, key, title, namespace, status, release, author, assignee,
       version, metadata, archived_at, created_at, updated_at
FROM objects
WHERE archived_at IS NULL
  AND (sqlc.narg('object_type') IS NULL OR type = sqlc.narg('object_type'))
  AND (sqlc.narg('status') IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('namespace') IS NULL OR namespace = sqlc.narg('namespace'))
  AND (sqlc.narg('release') IS NULL OR release = sqlc.narg('release'))
  AND (sqlc.narg('assignee') IS NULL OR assignee = sqlc.narg('assignee'))
  AND (sqlc.narg('project_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = objects.id
          AND l.dst_oid = sqlc.narg('project_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('sprint_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = objects.id
          AND l.dst_oid = sqlc.narg('sprint_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('tag') IS NULL OR EXISTS (
        SELECT 1 FROM object_tags ot
        JOIN tags t ON t.id = ot.tag_id
        WHERE ot.oid = objects.id AND t.name = sqlc.narg('tag')
  ));

-- name: SearchObjects :many
SELECT id, type, key, title, namespace, status, release, author, assignee,
       version, metadata, archived_at, created_at, updated_at
FROM objects
WHERE archived_at IS NULL
  AND (key LIKE '%' || sqlc.arg('query') || '%'
       OR title LIKE '%' || sqlc.arg('query') || '%'
       OR metadata LIKE '%' || sqlc.arg('query') || '%')
  AND (sqlc.narg('object_type') IS NULL OR type = sqlc.narg('object_type'))
  AND (sqlc.narg('status') IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('namespace') IS NULL OR namespace = sqlc.narg('namespace'))
  AND (sqlc.narg('release') IS NULL OR release = sqlc.narg('release'))
  AND (sqlc.narg('assignee') IS NULL OR assignee = sqlc.narg('assignee'))
  AND (sqlc.narg('project_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = objects.id
          AND l.dst_oid = sqlc.narg('project_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('sprint_id') IS NULL OR EXISTS (
        SELECT 1 FROM links l
        WHERE l.src_oid = objects.id
          AND l.dst_oid = sqlc.narg('sprint_id')
          AND l.link_type = 'links_to'
  ))
  AND (sqlc.narg('tag') IS NULL OR EXISTS (
        SELECT 1 FROM object_tags ot
        JOIN tags t ON t.id = ot.tag_id
        WHERE ot.oid = objects.id AND t.name = sqlc.narg('tag')
  ));
