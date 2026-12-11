-- name: InsertAPIToken :exec
INSERT INTO api_tokens (id, tenant_id, user_id, name, scope, token_hash, created_at, expires_at)
VALUES (@id, @tenant_id, @user_id, @name, @scope, @token_hash, @created_at, @expires_at);

-- name: ListAPITokens :many
-- A user sees only its own tokens in the organization of the session.
SELECT id, user_id, name, scope, created_at, expires_at, last_used_at, revoked_at
FROM api_tokens
WHERE tenant_id = @tenant_id AND user_id = @user_id
ORDER BY created_at DESC, id DESC;

-- name: RevokeAPIToken :execrows
UPDATE api_tokens
SET revoked_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: TouchAPIToken :exec
UPDATE api_tokens
SET last_used_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND (last_used_at IS NULL OR last_used_at < @stale_before);
