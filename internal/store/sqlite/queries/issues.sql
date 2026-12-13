-- name: GetIssueByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, i.issue_type
FROM issues i
JOIN objects o ON o.id = i.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: InsertIssue :exec
INSERT INTO issues (oid, issue_type)
VALUES (sqlc.arg('oid'), sqlc.arg('issue_type'));

-- name: UpdateIssue :execrows
UPDATE issues
SET issue_type = sqlc.arg('issue_type')
WHERE oid = sqlc.arg('oid');
