-- name: InsertSystemEvent :one
INSERT INTO system_events (level, source, code, message, payload, actor_user_id)
VALUES (
    sqlc.arg(level),
    sqlc.arg(source),
    sqlc.arg(code),
    sqlc.arg(message),
    sqlc.arg(payload),
    sqlc.narg(actor_user_id)
)
RETURNING *;

-- name: ListRecentSystemEvents :many
SELECT *
FROM system_events
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);
