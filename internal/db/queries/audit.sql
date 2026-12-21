-- name: WriteAudit :exec
INSERT INTO audit_log (user_id, event, target, source)
VALUES (sqlc.narg(user_id), @event, sqlc.narg(target), @source);
