-- name: GetGoalByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at
FROM goals g
JOIN objects o ON o.id = g.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: ListGoals :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at
FROM goals g
JOIN objects o ON o.id = g.oid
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

-- name: InsertGoal :exec
INSERT INTO goals (oid)
VALUES (sqlc.arg('oid'));

-- name: GetTagByName :one
SELECT id, name, created_at
FROM tags
WHERE name = sqlc.arg('name')
LIMIT 1;

-- name: ListTags :many
SELECT t.name, COUNT(ot.oid) AS object_count
FROM tags t
LEFT JOIN object_tags ot ON ot.tag_id = t.id
GROUP BY t.id, t.name
ORDER BY t.name ASC;

-- name: ListObjectTags :many
SELECT t.id, t.name, t.created_at
FROM object_tags ot
JOIN tags t ON t.id = ot.tag_id
WHERE ot.oid = sqlc.arg('oid')
ORDER BY t.name ASC;

-- name: InsertTag :exec
INSERT INTO tags (id, name, created_at)
VALUES (sqlc.arg('id'), sqlc.arg('name'), sqlc.arg('created_at'));

-- name: AddObjectTag :exec
INSERT OR IGNORE INTO object_tags (oid, tag_id, created_at)
VALUES (sqlc.arg('oid'), sqlc.arg('tag_id'), sqlc.arg('created_at'));

-- name: RemoveObjectTag :execrows
DELETE FROM object_tags
WHERE oid = sqlc.arg('oid') AND tag_id = sqlc.arg('tag_id');

-- name: DeleteTagIfUnused :execrows
DELETE FROM tags
WHERE id = sqlc.arg('tag_id')
  AND NOT EXISTS (
        SELECT 1 FROM object_tags ot WHERE ot.tag_id = tags.id
  );

-- name: GetCommentByKey :one
SELECT c.id, c.key, c.oid, o.key AS object_key, c.author, c.body,
       c.created_at, c.updated_at
FROM comments c
JOIN objects o ON o.id = c.oid
WHERE c.key = sqlc.arg('key')
LIMIT 1;

-- name: ListComments :many
SELECT c.id, c.key, c.oid, o.key AS object_key, c.author, c.body,
       c.created_at, c.updated_at
FROM comments c
JOIN objects o ON o.id = c.oid
WHERE c.oid = sqlc.arg('oid')
ORDER BY c.created_at ASC, c.key ASC;

-- name: InsertComment :exec
INSERT INTO comments (id, key, oid, author, body, created_at, updated_at)
VALUES (
    sqlc.arg('id'), sqlc.arg('key'), sqlc.arg('oid'), sqlc.arg('author'),
    sqlc.arg('body'), sqlc.arg('created_at'), sqlc.arg('updated_at')
);

-- name: UpdateCommentBody :execrows
UPDATE comments
SET body = sqlc.arg('body'), updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id');

-- name: DeleteComment :execrows
DELETE FROM comments
WHERE id = sqlc.arg('id');
