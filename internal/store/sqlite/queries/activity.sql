-- name: InsertActivity :exec
INSERT INTO activity_log (id, oid, actor, action, field, old_val, new_val, summary, created_at)
VALUES (sqlc.arg('id'), sqlc.narg('oid'), sqlc.arg('actor'), sqlc.arg('action'),
        sqlc.narg('field'), sqlc.narg('old_val'), sqlc.narg('new_val'),
        sqlc.narg('summary'), sqlc.arg('created_at'));

-- name: ListActivity :many
SELECT id, oid, actor, action, field, old_val, new_val, summary, created_at
FROM activity_log
WHERE (sqlc.narg('oid') IS NULL OR oid = sqlc.narg('oid'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit');
