-- name: GetWikiByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, w.slug
FROM wikis w
JOIN objects o ON o.id = w.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: GetWikiBySlug :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, w.slug
FROM wikis w
JOIN objects o ON o.id = w.oid
WHERE w.slug = sqlc.arg('slug')
LIMIT 1;

-- name: ListWikis :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, w.slug
FROM wikis w
JOIN objects o ON o.id = w.oid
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

-- name: InsertWiki :exec
INSERT INTO wikis (oid, slug)
VALUES (sqlc.arg('oid'), sqlc.arg('slug'));

-- name: GetSkillByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, s.slug
FROM skills s
JOIN objects o ON o.id = s.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: GetSkillBySlug :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, s.slug
FROM skills s
JOIN objects o ON o.id = s.oid
WHERE s.slug = sqlc.arg('slug')
LIMIT 1;

-- name: ListSkills :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, s.slug
FROM skills s
JOIN objects o ON o.id = s.oid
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

-- name: InsertSkill :exec
INSERT INTO skills (oid, slug)
VALUES (sqlc.arg('oid'), sqlc.arg('slug'));

-- name: GetProfileByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, p.slug, p.role
FROM profiles p
JOIN objects o ON o.id = p.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: GetProfileBySlug :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, p.slug, p.role
FROM profiles p
JOIN objects o ON o.id = p.oid
WHERE p.slug = sqlc.arg('slug')
LIMIT 1;

-- name: ListProfiles :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, p.slug, p.role
FROM profiles p
JOIN objects o ON o.id = p.oid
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

-- name: InsertProfile :exec
INSERT INTO profiles (oid, slug, role)
VALUES (sqlc.arg('oid'), sqlc.arg('slug'), sqlc.narg('role'));

-- name: UpdateProfile :execrows
UPDATE profiles
SET slug = sqlc.arg('slug'), role = sqlc.narg('role')
WHERE oid = sqlc.arg('oid');

-- name: AddProfileSkill :exec
INSERT INTO profile_skills (profile_oid, skill_oid, position)
VALUES (sqlc.arg('profile_oid'), sqlc.arg('skill_oid'), sqlc.arg('position'));

-- name: RemoveProfileSkill :execrows
DELETE FROM profile_skills
WHERE profile_oid = sqlc.arg('profile_oid') AND skill_oid = sqlc.arg('skill_oid');

-- name: GetNextProfileSkillPosition :one
SELECT COALESCE(MAX(position), -1) + 1 AS next_position
FROM profile_skills
WHERE profile_oid = sqlc.arg('profile_oid');

-- name: ListProfileSkills :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, s.slug, ps.position
FROM profile_skills ps
JOIN objects o ON o.id = ps.skill_oid
JOIN skills s ON s.oid = ps.skill_oid
WHERE ps.profile_oid = sqlc.arg('profile_oid')
ORDER BY ps.position ASC, o.key ASC;

-- name: GetMemoryByKey :one
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, m.scope
FROM memories m
JOIN objects o ON o.id = m.oid
WHERE o.key = sqlc.arg('key')
LIMIT 1;

-- name: ListMemories :many
SELECT o.id, o.type, o.key, o.title, o.namespace, o.status, o.release,
       o.author, o.assignee, o.version, o.metadata, o.archived_at,
       o.created_at, o.updated_at, m.scope
FROM memories m
JOIN objects o ON o.id = m.oid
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
  ))
  AND (sqlc.narg('scope') IS NULL OR m.scope = sqlc.narg('scope'));

-- name: InsertMemory :exec
INSERT INTO memories (oid, scope)
VALUES (sqlc.arg('oid'), sqlc.arg('scope'));

-- name: UpdateMemory :execrows
UPDATE memories
SET scope = sqlc.arg('scope')
WHERE oid = sqlc.arg('oid');
