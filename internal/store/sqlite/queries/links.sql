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
SELECT
    l.id,
    l.src_oid,
    l.dst_oid,
    l.link_type,
    l.created_at,
    src.key AS src_key,
    dst.key AS dst_key
FROM links l
JOIN objects src ON src.id = l.src_oid
JOIN objects dst ON dst.id = l.dst_oid
WHERE l.src_oid = sqlc.arg('oid') OR l.dst_oid = sqlc.arg('oid')
ORDER BY l.created_at ASC, l.id ASC;

-- name: ListActiveBlockers :many
SELECT src.key AS src_key
FROM links l
JOIN objects src ON src.id = l.src_oid
WHERE l.dst_oid = sqlc.arg('dst_oid')
  AND l.link_type = 'blocks'
  AND src.archived_at IS NULL
  AND src.status NOT IN ('done', 'closed', 'canceled', 'superseded')
ORDER BY src.key ASC;
