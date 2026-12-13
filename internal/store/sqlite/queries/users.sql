-- name: EnsureUser :exec
INSERT INTO users (handle, display_name, created_at)
VALUES (sqlc.arg('handle'), sqlc.narg('display_name'), sqlc.arg('created_at'))
ON CONFLICT (handle) DO NOTHING;
