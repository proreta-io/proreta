-- name: GetAccount :one
SELECT a.telegram_user_id, a.bot_id, a.name, a.linked_at
FROM telegram_accounts AS a
WHERE a.user_id = @user_id;

-- name: LinkedMembers :many
-- The members the bot can write to, by the same conditions as page_contact.
SELECT a.user_id
FROM telegram_accounts AS a
JOIN memberships AS m ON m.user_id = a.user_id AND m.tenant_id = @tenant_id
JOIN users AS u ON u.id = a.user_id
WHERE a.bot_id = @bot_id AND u.status = 'active' AND NOT u.password_must_change
ORDER BY a.user_id;

-- name: PersonByTelegramID :one
-- The active user behind a Telegram account. The caller still checks the organization.
SELECT u.id
FROM telegram_accounts AS a
JOIN users AS u ON u.id = a.user_id
WHERE a.telegram_user_id = @telegram_user_id AND a.bot_id = @bot_id
  AND u.status = 'active' AND NOT u.password_must_change;

-- name: UserLabel :one
SELECT COALESCE(NULLIF(display_name, ''), email::text)::text FROM users WHERE id = @id;

-- name: PutAccountCode :exec
INSERT INTO telegram_account_codes (user_id, code_hash, expires_at)
VALUES (@user_id, @code_hash, @expires_at)
ON CONFLICT (user_id) DO UPDATE SET code_hash = excluded.code_hash, expires_at = excluded.expires_at;

-- name: LockCodeOwner :exec
-- The order of the admin actions that end the links: the user first, then the codes.
SELECT u.id FROM telegram_account_codes AS c JOIN users AS u ON u.id = c.user_id WHERE c.code_hash = @code_hash FOR KEY SHARE OF u;

-- name: TakeAccountCode :one
DELETE FROM telegram_account_codes AS c
USING users AS u
WHERE c.code_hash = @code_hash AND c.expires_at > @now AND u.id = c.user_id AND u.status = 'active'
RETURNING c.user_id;

-- name: DeleteAccountCode :exec
DELETE FROM telegram_account_codes WHERE user_id = @user_id;

-- name: TelegramIDTaken :one
-- Whether the Telegram account belongs to another active user.
SELECT EXISTS (SELECT 1 FROM telegram_accounts AS a JOIN users AS u ON u.id = a.user_id
    WHERE a.telegram_user_id = @telegram_user_id AND a.user_id <> @user_id AND u.status = 'active');

-- name: ReleaseTelegramID :one
-- A Telegram account belongs to one user. The caller checked that an earlier one is not active any more.
DELETE FROM telegram_accounts WHERE telegram_user_id = @telegram_user_id AND user_id <> @user_id
RETURNING user_id;

-- name: PutAccount :exec
INSERT INTO telegram_accounts (user_id, telegram_user_id, bot_id, name, linked_at)
VALUES (@user_id, @telegram_user_id, @bot_id, @name, @linked_at)
ON CONFLICT (user_id) DO UPDATE
SET telegram_user_id = excluded.telegram_user_id, bot_id = excluded.bot_id, name = excluded.name, linked_at = excluded.linked_at;

-- name: DeleteAccount :execrows
DELETE FROM telegram_accounts WHERE user_id = @user_id;

-- name: DropGroupCodes :exec
-- One open code per person, and no expired ones.
DELETE FROM telegram_group_codes WHERE tenant_id = @tenant_id AND (user_id = @user_id OR expires_at <= @now);

-- name: InsertGroupCode :exec
INSERT INTO telegram_group_codes (tenant_id, code_hash, user_id, project_id, channel_id, expires_at)
VALUES (@tenant_id, @code_hash, @user_id, sqlc.narg('project_id'), sqlc.narg('channel_id'), @expires_at);

-- name: TakeGroupCode :one
-- Only the person who made the code can use it; for anybody else it stays usable.
DELETE FROM telegram_group_codes
WHERE tenant_id = @tenant_id AND code_hash = @code_hash AND user_id = @user_id AND expires_at > @now
RETURNING project_id, channel_id;

-- name: InsertMessage :exec
INSERT INTO telegram_messages (tenant_id, id, bot_id, chat_id, message_id, channel_id, incident_id, page_id, has_button)
VALUES (@tenant_id, @id, @bot_id, @chat_id, @message_id, sqlc.narg('channel_id'), @incident_id, sqlc.narg('page_id'), @has_button);

-- name: LastMessage :one
SELECT message_id
FROM telegram_messages
WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND channel_id = @channel_id AND bot_id = @bot_id AND chat_id = @chat_id
ORDER BY created_at DESC, id DESC
LIMIT 1;
