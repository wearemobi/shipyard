-- name: GetProjectByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, p.slug, p.repo_url
FROM projects p
JOIN objects o ON o.id = p.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: GetProjectBySlug :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, p.slug, p.repo_url
FROM projects p
JOIN objects o ON o.id = p.oid
WHERE p.slug = sqlc.arg('slug')
LIMIT 1;

-- name: ListProjects :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, p.slug, p.repo_url
FROM projects p
JOIN objects o ON o.id = p.oid
WHERE o.archived_at IS NULL
ORDER BY o.key ASC;

-- name: InsertProject :exec
INSERT INTO projects (oid, slug, repo_url)
VALUES (sqlc.arg('oid'), sqlc.arg('slug'), sqlc.narg('repo_url'));

-- name: UpdateProject :execrows
UPDATE projects
SET slug = sqlc.arg('slug'), repo_url = sqlc.narg('repo_url')
WHERE oid = sqlc.arg('oid');
