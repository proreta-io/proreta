-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The channel type telegram: config_encrypted holds the bot token, telegram_chat_id the chat (not a
-- secret). Rows of the existing types keep their shape, so the previous version keeps working.
ALTER TABLE notification_channels
    ADD COLUMN telegram_chat_id text,
    ADD CONSTRAINT notification_channels_telegram_chat_id_check
        CHECK (telegram_chat_id ~ '^(-?[1-9][0-9]{0,15}|@[A-Za-z][A-Za-z0-9_]{3,31})$'),
    DROP CONSTRAINT notification_channels_type_check,
    ADD CONSTRAINT notification_channels_type_check
        CHECK (type IN ('slack_webhook', 'webhook', 'telegram')),
    DROP CONSTRAINT notification_channels_webhook_shape,
    ADD CONSTRAINT notification_channels_webhook_shape CHECK (
        (type = 'webhook' AND content_type IS NOT NULL AND body_template IS NOT NULL AND mention = '{}'::text[] AND telegram_chat_id IS NULL)
        OR (type = 'slack_webhook' AND content_type IS NULL AND body_template IS NULL AND telegram_chat_id IS NULL)
        OR (type = 'telegram' AND content_type IS NULL AND body_template IS NULL AND mention = '{}'::text[] AND telegram_chat_id IS NOT NULL));
