-- name: InsertLink :exec
INSERT INTO links (id, src_oid, dst_oid, link_type, created_at)
VALUES (sqlc.arg('id'), sqlc.arg('src_oid'), sqlc.arg('dst_oid'),
        sqlc.arg('link_type'), sqlc.arg('created_at'));

-- name: DeleteLink :execrows
DELETE FROM links
WHERE src_oid = sqlc.arg('src_oid')
  AND link_type = sqlc.arg('link_type')
  AND dst_oid = sqlc.arg('dst_oid');

-- name: ListLinks :many
SELECT id, src_oid, dst_oid, link_type, created_at
FROM links
WHERE src_oid = sqlc.arg('oid') OR dst_oid = sqlc.arg('oid')
ORDER BY created_at ASC, id ASC;
