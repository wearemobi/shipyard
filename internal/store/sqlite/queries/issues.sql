-- name: GetIssueByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, i.issue_type
FROM issues i
JOIN objects o ON o.id = i.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: ListIssues :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, i.issue_type
FROM issues i
JOIN objects o ON o.id = i.oid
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

-- name: InsertIssue :exec
INSERT INTO issues (oid, issue_type)
VALUES (sqlc.arg('oid'), sqlc.arg('issue_type'));

-- name: UpdateIssue :execrows
UPDATE issues
SET issue_type = sqlc.arg('issue_type')
WHERE oid = sqlc.arg('oid');
