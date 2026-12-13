-- name: GetLatestContent :one
SELECT id, oid, version, content_type, body, author, created_at
FROM contents
WHERE oid = sqlc.arg('oid')
ORDER BY version DESC
LIMIT 1;

-- name: GetContentByVersion :one
SELECT id, oid, version, content_type, body, author, created_at
FROM contents
WHERE oid = sqlc.arg('oid') AND version = sqlc.arg('version')
LIMIT 1;

-- name: InsertContent :exec
INSERT INTO contents (id, oid, version, content_type, body, author, created_at)
VALUES (sqlc.arg('id'), sqlc.arg('oid'), sqlc.arg('version'),
        sqlc.arg('content_type'), sqlc.arg('body'), sqlc.arg('author'),
        sqlc.arg('created_at'));
