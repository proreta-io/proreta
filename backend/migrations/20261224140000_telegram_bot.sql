-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The Telegram bot of the installation. No runtime role reads the row directly: the platform admin
-- goes through admin_telegram_bot_*, the api and jobs through telegram_bot_*. No row or no token: no
-- bot. A removed bot keeps its row, because its reader can still have a request open under the lease.
-- reader_id and lease_until choose the one api replica that reads the updates; update_offset is the
-- first update nobody has handled yet.
CREATE TABLE telegram_bot (
    id            boolean PRIMARY KEY DEFAULT true CHECK (id),
    token_sealed  bytea CHECK (octet_length(token_sealed) BETWEEN 1 AND 1024),
    bot_id        bigint NOT NULL CHECK (bot_id > 0),
    username      text NOT NULL CHECK (username ~ '^[A-Za-z0-9_]{1,64}$'),
    version       uuid NOT NULL DEFAULT gen_random_uuid(),
    update_offset bigint NOT NULL DEFAULT 0,
    reader_id     uuid,
    lease_until   timestamptz,
    last_read_at  timestamptz,
    last_error    text CHECK (length(last_error) <= 40),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    updated_by    uuid,
    CHECK ((reader_id IS NULL) = (lease_until IS NULL))
);
REVOKE ALL ON telegram_bot FROM proreta_api, proreta_worker;

-- The Telegram account of a user, whatever the organization. A link counts only for the bot it was
-- made with: another bot cannot write to a person who never started it.
CREATE TABLE telegram_accounts (
    user_id          uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    telegram_user_id bigint NOT NULL UNIQUE CHECK (telegram_user_id > 0),
    bot_id           bigint NOT NULL,
    name             text NOT NULL CHECK (char_length(name) <= 130),
    linked_at        timestamptz NOT NULL DEFAULT now()
);
-- One open code per user. Only the SHA-256 of a code is stored.
CREATE TABLE telegram_account_codes (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    code_hash  bytea NOT NULL UNIQUE CHECK (octet_length(code_hash) = 32),
    expires_at timestamptz NOT NULL
);
REVOKE ALL ON telegram_accounts, telegram_account_codes FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON telegram_accounts, telegram_account_codes TO proreta_api;

-- A deleted account keeps its row in users, so no foreign key removes its link.
-- +goose StatementBegin
CREATE FUNCTION telegram_forget_deleted_user() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'public', 'pg_temp'
    AS $$
BEGIN
    DELETE FROM telegram_accounts WHERE user_id = NEW.id;
    DELETE FROM telegram_account_codes WHERE user_id = NEW.id;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION telegram_forget_deleted_user() FROM PUBLIC;
CREATE TRIGGER users_telegram_forget_deleted AFTER UPDATE OF status ON users
    FOR EACH ROW WHEN (NEW.status = 'deleted') EXECUTE FUNCTION telegram_forget_deleted_user();

-- The channel type telegram_bot: a group linked to the bot of the installation. It has no secret of its
-- own and never gets restricted incidents. The previous version lists such a channel and cannot
-- send to it.
ALTER TABLE notification_channels
    ADD COLUMN telegram_bot_id bigint,
    DROP CONSTRAINT notification_channels_type_check,
    ADD CONSTRAINT notification_channels_type_check
        CHECK (type IN ('slack_webhook', 'webhook', 'telegram', 'telegram_bot')),
    DROP CONSTRAINT notification_channels_config_present,
    ADD CONSTRAINT notification_channels_config_present
        CHECK (deleted_at IS NOT NULL OR (config_encrypted IS NOT NULL) = (type <> 'telegram_bot')),
    DROP CONSTRAINT notification_channels_webhook_shape,
    ADD CONSTRAINT notification_channels_webhook_shape CHECK (
        (type = 'webhook' AND content_type IS NOT NULL AND body_template IS NOT NULL AND mention = '{}'::text[] AND telegram_chat_id IS NULL AND telegram_bot_id IS NULL)
        OR (type = 'slack_webhook' AND content_type IS NULL AND body_template IS NULL AND telegram_chat_id IS NULL AND telegram_bot_id IS NULL)
        OR (type = 'telegram' AND content_type IS NULL AND body_template IS NULL AND mention = '{}'::text[] AND telegram_chat_id IS NOT NULL AND telegram_bot_id IS NULL)
        OR (type = 'telegram_bot' AND content_type IS NULL AND body_template IS NULL AND mention = '{}'::text[] AND telegram_chat_id IS NOT NULL AND telegram_bot_id IS NOT NULL AND NOT allow_restricted));
-- admin_telegram_bot_set and admin_telegram_bot_clear change the status of the linked groups of
-- every organization.
CREATE POLICY owner_telegram_bot_update ON notification_channels FOR UPDATE TO proreta_owner
    USING (type = 'telegram_bot') WITH CHECK (type = 'telegram_bot');

-- One-time codes that link a group: who asked, and the channel to create (or to link again).
CREATE TABLE telegram_group_codes (
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    code_hash  bytea NOT NULL CHECK (octet_length(code_hash) = 32),
    user_id    uuid NOT NULL REFERENCES users (id),
    project_id uuid,
    channel_id uuid,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, code_hash),
    FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, channel_id) REFERENCES notification_channels (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX telegram_group_codes_expires_idx ON telegram_group_codes (tenant_id, expires_at);

-- The messages of the bot that carry a button, so that it can be removed when it no longer applies.
CREATE TABLE telegram_messages (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    id          uuid NOT NULL,
    bot_id      bigint NOT NULL,
    chat_id     text NOT NULL CHECK (length(chat_id) BETWEEN 1 AND 40),
    message_id  bigint NOT NULL,
    channel_id  uuid,
    incident_id uuid NOT NULL,
    has_button  boolean NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id, channel_id) REFERENCES notification_channels (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX telegram_messages_incident_idx ON telegram_messages (tenant_id, incident_id, channel_id);
CREATE INDEX telegram_messages_button_idx ON telegram_messages (created_at) WHERE has_button;
-- auth_revoke_user_sessions finds the codes of a person in every organization.
CREATE POLICY owner_codes_revoke ON telegram_group_codes FOR SELECT TO proreta_owner USING (true);

-- As before, and: whoever had the session could link a Telegram account, so the link and the open codes
-- end with the sessions and the API tokens. The codes go first: a link in progress holds its code, so
-- the delete waits for it and then finds the account.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_revoke_user_sessions(p_user_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT s.tenant_id FROM sessions AS s WHERE s.user_id = p_user_id
             UNION SELECT k.tenant_id FROM api_tokens AS k WHERE k.user_id = p_user_id AND k.revoked_at IS NULL
             UNION SELECT g.tenant_id FROM telegram_group_codes AS g WHERE g.user_id = p_user_id LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM sessions AS s WHERE s.tenant_id = t AND s.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
        UPDATE api_tokens AS k SET revoked_at = now() WHERE k.tenant_id = t AND k.user_id = p_user_id AND k.revoked_at IS NULL;
        DELETE FROM telegram_group_codes AS g WHERE g.tenant_id = t AND g.user_id = p_user_id;
    END LOOP;
    DELETE FROM telegram_account_codes AS c WHERE c.user_id = p_user_id;
    DELETE FROM telegram_accounts AS a WHERE a.user_id = p_user_id;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$$;
-- +goose StatementEnd

-- telegram_take_stale_buttons works for every organization.
CREATE POLICY owner_stale_buttons ON telegram_messages TO proreta_owner USING (true) WITH CHECK (true);

ALTER TABLE telegram_group_codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE telegram_group_codes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON telegram_group_codes
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE telegram_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE telegram_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON telegram_messages
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
REVOKE ALL ON telegram_group_codes, telegram_messages FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON telegram_group_codes TO proreta_api;
GRANT SELECT, INSERT ON telegram_messages TO proreta_worker;
-- A group that becomes a supergroup gets another chat id, which jobs learns when it sends.
GRANT UPDATE (telegram_chat_id) ON notification_channels TO proreta_worker;

-- +goose StatementBegin
CREATE FUNCTION admin_telegram_bot_get(p_actor uuid) RETURNS TABLE(bot_id bigint, username text, last_read_at timestamptz, last_error text, updated_at timestamptz)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY SELECT b.bot_id, b.username, b.last_read_at, b.last_error, b.updated_at FROM telegram_bot AS b WHERE b.token_sealed IS NOT NULL;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_telegram_bot_get(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_telegram_bot_get(uuid) TO proreta_api;

-- Stores the token. The groups linked to this bot work (again), those of another bot are marked
-- failed. The lease stays, so a new token never gives the bot a second reader.
-- +goose StatementBegin
CREATE FUNCTION admin_telegram_bot_set(p_actor uuid, p_token_sealed bytea, p_bot_id bigint, p_username text, p_audit_id uuid, p_ip inet) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_old    bigint;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT b.bot_id INTO v_old FROM telegram_bot AS b WHERE b.token_sealed IS NOT NULL FOR UPDATE;
    INSERT INTO telegram_bot AS b (token_sealed, bot_id, username, updated_by)
    VALUES (p_token_sealed, p_bot_id, p_username, p_actor)
    ON CONFLICT (id) DO UPDATE
    SET token_sealed = excluded.token_sealed, bot_id = excluded.bot_id, username = excluded.username,
        version = gen_random_uuid(), last_error = NULL, updated_at = now(), updated_by = excluded.updated_by,
        last_read_at = CASE WHEN b.bot_id = excluded.bot_id THEN b.last_read_at END,
        update_offset = CASE WHEN b.bot_id = excluded.bot_id THEN b.update_offset ELSE 0 END;
    UPDATE notification_channels AS c
    SET status = CASE WHEN c.telegram_bot_id = p_bot_id THEN 'active' ELSE 'failed' END, updated_at = now()
    WHERE c.type = 'telegram_bot' AND c.deleted_at IS NULL
      AND c.status <> CASE WHEN c.telegram_bot_id = p_bot_id THEN 'active' ELSE 'failed' END;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.telegram_bot.updated', 'telegram_bot', p_bot_id::text,
                            jsonb_build_object('username', p_username, 'replaced', v_old IS NOT NULL AND v_old <> p_bot_id), p_ip);
    END IF;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_telegram_bot_set(uuid,bytea,bigint,text,uuid,inet) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_telegram_bot_set(uuid,bytea,bigint,text,uuid,inet) TO proreta_api;

-- +goose StatementBegin
CREATE FUNCTION admin_telegram_bot_clear(p_actor uuid, p_audit_id uuid, p_ip inet) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_old    telegram_bot%ROWTYPE;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    UPDATE telegram_bot SET token_sealed = NULL, version = gen_random_uuid(), last_error = NULL, updated_at = now(), updated_by = p_actor
    WHERE token_sealed IS NOT NULL RETURNING * INTO v_old;
    IF v_old.bot_id IS NULL THEN
        RETURN false;
    END IF;
    UPDATE notification_channels AS c SET status = 'failed', updated_at = now()
    WHERE c.type = 'telegram_bot' AND c.deleted_at IS NULL AND c.status = 'active';
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.telegram_bot.removed', 'telegram_bot', v_old.bot_id::text,
                            jsonb_build_object('username', v_old.username), p_ip);
    END IF;
    RETURN true;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_telegram_bot_clear(uuid,uuid,inet) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_telegram_bot_clear(uuid,uuid,inet) TO proreta_api;

-- The bot for the processes that send.
-- +goose StatementBegin
CREATE FUNCTION telegram_bot_get() RETURNS TABLE(token_sealed bytea, bot_id bigint, username text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT b.token_sealed, b.bot_id, b.username FROM telegram_bot AS b WHERE b.token_sealed IS NOT NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION telegram_bot_get() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION telegram_bot_get() TO proreta_api, proreta_worker;

-- Takes or renews the lease of the reader. No row: there is no bot, or another replica reads it.
-- +goose StatementBegin
CREATE FUNCTION telegram_bot_lease(p_reader uuid, p_seconds integer) RETURNS TABLE(token_sealed bytea, bot_id bigint, username text, version uuid, update_offset bigint)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    UPDATE telegram_bot AS b
    SET reader_id = p_reader, lease_until = clock_timestamp() + make_interval(secs => least(greatest(p_seconds, 1), 300))
    WHERE b.token_sealed IS NOT NULL
      AND (b.reader_id IS NULL OR b.reader_id = p_reader OR b.lease_until <= clock_timestamp())
    RETURNING b.token_sealed, b.bot_id, b.username, b.version, b.update_offset
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION telegram_bot_lease(uuid,integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION telegram_bot_lease(uuid,integer) TO proreta_api;

-- Records what the reader did and renews its lease. False: the reader lost the lease or the bot
-- changed, so it must stop. The offset can go back:
-- after a week without updates Telegram starts again at a random id.
-- +goose StatementBegin
CREATE FUNCTION telegram_bot_progress(p_reader uuid, p_version uuid, p_offset bigint, p_error text, p_seconds integer) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
BEGIN
    UPDATE telegram_bot AS b
    SET update_offset = p_offset, last_error = left(p_error, 40),
        last_read_at = CASE WHEN p_error IS NULL THEN now() ELSE b.last_read_at END,
        lease_until = clock_timestamp() + make_interval(secs => least(greatest(p_seconds, 1), 300))
    WHERE b.reader_id = p_reader AND b.version = p_version AND b.lease_until > clock_timestamp();
    RETURN FOUND;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION telegram_bot_progress(uuid,uuid,bigint,text,integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION telegram_bot_progress(uuid,uuid,bigint,text,integer) TO proreta_api;

-- +goose StatementBegin
CREATE FUNCTION telegram_bot_release(p_reader uuid) RETURNS void
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    UPDATE telegram_bot SET reader_id = NULL, lease_until = NULL WHERE reader_id = p_reader
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION telegram_bot_release(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION telegram_bot_release(uuid) TO proreta_api;

-- Takes the messages whose button no longer applies, because the incident is acknowledged or resolved.
-- The caller removes the buttons. A lost removal does no harm: every press is checked again. Records
-- that no later message answers any more are deleted.
-- +goose StatementBegin
CREATE FUNCTION telegram_take_stale_buttons(n integer) RETURNS TABLE(bot_id bigint, chat_id text, message_id bigint)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    WITH old AS (
        DELETE FROM telegram_messages AS m
        USING incidents AS i
        WHERE i.tenant_id = m.tenant_id AND i.id = m.incident_id AND NOT m.has_button
          AND i.resolved_at < now() - interval '1 day'
    ), stale AS (
        SELECT m.tenant_id, m.id
        FROM telegram_messages AS m
        JOIN incidents AS i ON i.tenant_id = m.tenant_id AND i.id = m.incident_id
        WHERE m.has_button AND (i.acknowledged_at IS NOT NULL OR i.resolved_at IS NOT NULL)
        ORDER BY m.created_at
        LIMIT least(greatest(n, 0), 100)
        FOR UPDATE OF m SKIP LOCKED
    )
    UPDATE telegram_messages AS m SET has_button = false
    FROM stale
    WHERE m.tenant_id = stale.tenant_id AND m.id = stale.id
    RETURNING m.bot_id, m.chat_id, m.message_id
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION telegram_take_stale_buttons(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION telegram_take_stale_buttons(integer) TO proreta_worker;

-- claim_deliveries leaves the messages of the bot to claim_bot_deliveries: a jobs process of the
-- previous version would fail them, because it does not know the channel type.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION claim_deliveries(n integer) RETURNS TABLE(id uuid, tenant_id uuid, kind text, monitor_id uuid, incident_id uuid, channel_id uuid, payload jsonb, attempts integer, created_at timestamp with time zone, claim_token uuid, specula_id uuid)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    UPDATE notification_deliveries AS d
    SET status = CASE WHEN d.attempts + 1 >= 5 THEN 'failed' ELSE 'pending' END,
        attempts = d.attempts + 1,
        last_error = 'lease_expired',
        lease_until = NULL,
        claim_token = NULL
    WHERE d.id IN (
        SELECT e.id FROM notification_deliveries AS e
        WHERE e.status = 'in_progress' AND e.lease_until <= now()
        FOR UPDATE SKIP LOCKED
    );

    UPDATE notification_deliveries AS d
    SET status = 'failed', last_error = 'tenant_deleted'
    WHERE d.id IN (
        SELECT e.id FROM notification_deliveries AS e
        JOIN tenants AS t ON t.id = e.tenant_id
        WHERE e.status = 'pending' AND t.deleted_at IS NOT NULL
        FOR UPDATE OF e SKIP LOCKED
    );

    WITH heads AS (
        -- The oldest open delivery of each subject and channel: a newer one waits for it.
        SELECT DISTINCT ON (o.monitor_id, o.specula_id, o.channel_id)
               o.id, o.tenant_id, o.channel_id, o.status, o.next_attempt_at, o.created_at
        FROM notification_deliveries AS o
        WHERE o.status IN ('pending', 'in_progress')
          AND NOT EXISTS (SELECT 1 FROM notification_channels AS c WHERE c.id = o.channel_id AND c.type = 'telegram_bot')
        ORDER BY o.monitor_id, o.specula_id, o.channel_id, o.created_at, o.id
    ), eligible AS (
        SELECT d.id, d.created_at,
               row_number() OVER (PARTITION BY d.channel_id ORDER BY d.created_at, d.id) AS rn
        FROM heads AS d
        WHERE d.status = 'pending'
          AND d.next_attempt_at <= now()
          AND EXISTS (
              SELECT 1 FROM tenants AS t
              WHERE t.id = d.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
          )
          AND NOT EXISTS (
              SELECT 1 FROM notification_deliveries AS p
              WHERE p.channel_id = d.channel_id AND p.status = 'in_progress'
          )
          -- A 429 is about the channel, not about one message: the others wait too.
          AND NOT EXISTS (
              SELECT 1 FROM notification_deliveries AS r
              WHERE r.channel_id = d.channel_id AND r.last_error = 'rate_limited' AND r.next_attempt_at > now()
          )
    ), picked AS (
        SELECT e.id FROM eligible AS e
        WHERE e.rn <= 2
        ORDER BY e.created_at, e.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        -- Locked after picking; a row another claimer took meanwhile is skipped or no longer pending.
        SELECT d.id
        FROM notification_deliveries AS d
        JOIN picked ON picked.id = d.id
        WHERE d.status = 'pending'
        FOR UPDATE OF d SKIP LOCKED
    )
    UPDATE notification_deliveries AS d
    SET status = 'in_progress',
        lease_until = now() + interval '2 minutes',
        claim_token = gen_random_uuid()
    FROM ready
    WHERE d.id = ready.id
    RETURNING d.id, d.tenant_id, d.kind, d.monitor_id, d.incident_id, d.channel_id, d.payload, d.attempts, d.created_at,
              d.claim_token, d.specula_id
$$;
-- +goose StatementEnd

-- claim_bot_deliveries asks which groups got a message in the last seconds. A message can be a day old
-- when it is sent, so the time of its creation does not help.
CREATE INDEX notification_deliveries_sent_idx ON notification_deliveries USING btree (sent_at) WHERE (sent_at IS NOT NULL);

-- The messages of the bot. All organizations share its limits, so they take turns: the first message of
-- each organization, then the second one. One message at a time for a group, and at most one in 3
-- seconds, because Telegram takes 20 a minute. Expired leases and deleted organizations are
-- handled by claim_deliveries.
-- +goose StatementBegin
CREATE FUNCTION claim_bot_deliveries(n integer) RETURNS TABLE(id uuid, tenant_id uuid, kind text, monitor_id uuid, incident_id uuid, channel_id uuid, payload jsonb, attempts integer, created_at timestamp with time zone, claim_token uuid, specula_id uuid)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    WITH heads AS (
        -- The oldest open delivery of each subject and channel: a newer one waits for it.
        SELECT DISTINCT ON (o.monitor_id, o.specula_id, o.channel_id)
               o.id, o.tenant_id, o.channel_id, o.status, o.next_attempt_at, o.created_at
        FROM notification_deliveries AS o
        JOIN notification_channels AS c ON c.id = o.channel_id AND c.type = 'telegram_bot'
        WHERE o.status IN ('pending', 'in_progress')
        ORDER BY o.monitor_id, o.specula_id, o.channel_id, o.created_at, o.id
    ), first_of_channel AS (
        SELECT DISTINCT ON (d.channel_id) d.id, d.tenant_id, d.channel_id, d.created_at
        FROM heads AS d
        JOIN tenants AS t ON t.id = d.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
        WHERE d.status = 'pending'
          AND d.next_attempt_at <= now()
        ORDER BY d.channel_id, d.created_at, d.id
    ), eligible AS (
        SELECT f.id, f.created_at, row_number() OVER (PARTITION BY f.tenant_id ORDER BY f.created_at, f.id) AS turn
        FROM first_of_channel AS f
        WHERE NOT EXISTS (
            SELECT 1 FROM notification_deliveries AS p WHERE p.channel_id = f.channel_id AND p.status = 'in_progress'
        ) AND NOT EXISTS (
            SELECT 1 FROM notification_deliveries AS p
            WHERE p.channel_id = f.channel_id AND p.sent_at > now() - interval '3 seconds'
        ) AND NOT EXISTS (
            -- A 429 is about the channel, not about one message: the others wait too.
            SELECT 1 FROM notification_deliveries AS r
            WHERE r.channel_id = f.channel_id AND r.last_error = 'rate_limited' AND r.next_attempt_at > now()
        )
    ), picked AS (
        SELECT e.id FROM eligible AS e
        ORDER BY e.turn, e.created_at, e.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        SELECT d.id
        FROM notification_deliveries AS d
        JOIN picked ON picked.id = d.id
        WHERE d.status = 'pending'
        FOR UPDATE OF d SKIP LOCKED
    )
    UPDATE notification_deliveries AS d
    SET status = 'in_progress',
        lease_until = now() + interval '2 minutes',
        claim_token = gen_random_uuid()
    FROM ready
    WHERE d.id = ready.id
    RETURNING d.id, d.tenant_id, d.kind, d.monitor_id, d.incident_id, d.channel_id, d.payload, d.attempts, d.created_at,
              d.claim_token, d.specula_id
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION claim_bot_deliveries(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION claim_bot_deliveries(integer) TO proreta_worker;
