-- name: InsertActivity :exec
INSERT INTO activity_log (id, oid, actor, action, field, old_val, new_val, summary, created_at)
VALUES (sqlc.arg('id'), sqlc.narg('oid'), sqlc.arg('actor'), sqlc.arg('action'),
        sqlc.narg('field'), sqlc.narg('old_val'), sqlc.narg('new_val'),
        sqlc.narg('summary'), sqlc.arg('created_at'));

-- name: ListActivity :many
SELECT activity_log.id, activity_log.oid, activity_log.actor, activity_log.action,
       activity_log.field, activity_log.old_val, activity_log.new_val,
       activity_log.summary, activity_log.created_at,
       o.key AS object_key
FROM activity_log
LEFT JOIN objects o ON o.id = activity_log.oid
WHERE (sqlc.narg('oid') IS NULL OR activity_log.oid = sqlc.narg('oid'))
ORDER BY activity_log.created_at DESC, activity_log.rowid DESC
LIMIT sqlc.arg('limit');
