-- OAuth identities and Workspace domains. auth_identities is global like users
-- (no tenant_id, no RLS); org_auth_domains is a tenant table.

-- name: GetIdentity :one
SELECT i.user_id, u.status, u.is_platform_admin
FROM auth_identities AS i
JOIN users AS u ON u.id = i.user_id
WHERE i.provider = @provider AND i.subject = @subject;

-- name: TouchIdentity :exec
UPDATE auth_identities
SET email = @email, hosted_domain = @hosted_domain, last_login_at = @now
WHERE provider = @provider AND subject = @subject;

-- name: InsertIdentity :exec
INSERT INTO auth_identities (user_id, provider, subject, email, hosted_domain, created_at, last_login_at)
VALUES (@user_id, @provider, @subject, @email, @hosted_domain, @now, @now);

-- name: ListIdentities :many
SELECT provider, email, created_at, last_login_at
FROM auth_identities
WHERE user_id = @user_id
ORDER BY provider;

-- name: SessionLinkedBySignIn :one
-- Whether the provider sign-in that opened the session also linked the provider to an account with a
-- password. One request writes the identity and then the session, so the identity is at most a few
-- seconds older. The window is shorter than linking a provider on the profile page, signing out and
-- signing in with it. A sign-in links only an account without an identity, so an older one means that
-- the user linked this one on the profile page.
SELECT EXISTS (
    SELECT 1
    FROM sessions AS s
    JOIN users AS u ON u.id = s.user_id
    JOIN auth_identities AS i ON i.user_id = s.user_id
    WHERE s.id = @session_id AND NOT s.opened_with_password AND u.password_hash IS NOT NULL
      AND i.created_at BETWEEN s.created_at - interval '5 seconds' AND s.created_at
      AND NOT EXISTS (SELECT 1 FROM auth_identities AS o WHERE o.user_id = i.user_id AND o.created_at < i.created_at)
);

-- name: SessionFreshFromProvider :one
-- Whether the session was opened by a provider sign-in after @not_before, with a provider account that
-- has the address of the user. That sign-in writes one time to both rows (oauthSession), so the equality
-- names the session itself: not one that replaced it, and not one of a user who linked a provider later.
SELECT EXISTS (
    SELECT 1
    FROM sessions AS s
    JOIN users AS u ON u.id = s.user_id
    JOIN auth_identities AS i ON i.user_id = s.user_id
    WHERE s.id = @session_id AND NOT s.opened_with_password AND s.created_at > @not_before
      AND i.last_login_at = s.created_at AND i.email = u.email
);

-- name: DeleteIdentity :execrows
DELETE FROM auth_identities
WHERE user_id = @user_id AND provider = @provider;

-- name: DeleteUnprovenIdentities :execrows
-- The provider accounts that were linked before anybody proved the address of the user. One that proved
-- it has the time of the verification and stays.
DELETE FROM auth_identities AS i
USING users AS u
WHERE i.user_id = @user_id AND u.id = i.user_id
  AND (u.email_verified_at IS NULL OR i.created_at < u.email_verified_at);

-- name: HasGoogleDomain :one
-- The proof of control for claiming a domain: the user's Google identity signed in or was linked
-- with that Workspace domain (hd) not before @not_before (a fresh sign-in).
SELECT EXISTS (
    SELECT 1 FROM auth_identities
    WHERE user_id = @user_id AND provider = 'google' AND hosted_domain = @domain
      AND last_login_at >= @not_before
);

-- name: LockUserForIdentities :one
-- Serialises link and unlink of one user, so two unlinks cannot both pass the last-method rule.
SELECT password_hash, status, is_platform_admin, is_system_admin, email
FROM users
WHERE id = @id
FOR UPDATE;

-- name: InsertOAuthUser :exec
-- A user created by an OAuth sign-in: no password, the provider's verified email.
INSERT INTO users (id, email, display_name, email_verified_at)
VALUES (@id, @email, @display_name, @verified_at);

-- name: MarkEmailVerified :exec
UPDATE users
SET email_verified_at = @verified_at
WHERE id = @id AND email_verified_at IS NULL;

-- name: ListAuthDomains :many
SELECT id, domain, default_role, enabled, created_at, updated_at
FROM org_auth_domains
WHERE tenant_id = @tenant_id
ORDER BY domain;

-- name: CountAuthDomains :one
SELECT count(*)
FROM org_auth_domains
WHERE tenant_id = @tenant_id;

-- name: InsertAuthDomain :exec
INSERT INTO org_auth_domains (id, tenant_id, domain, default_role, enabled, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @domain, @default_role, @enabled, @created_by, @now, @now);

-- name: LockAuthDomain :one
SELECT id, domain, default_role, enabled, created_at, updated_at
FROM org_auth_domains
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: UpdateAuthDomain :exec
UPDATE org_auth_domains
SET default_role = @default_role, enabled = @enabled, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteAuthDomain :execrows
DELETE FROM org_auth_domains
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ShareAuthDomainByName :one
-- The domain a sign-in joins through, re-read in the joining transaction (the lookup ran before
-- the tenant was known).
SELECT default_role
FROM org_auth_domains
WHERE tenant_id = @tenant_id AND domain = @domain AND enabled
FOR SHARE;

-- name: GetUserSignIn :one
SELECT password_hash, email
FROM users
WHERE id = @id;

-- name: LockUserForLink :one
-- Serialises the link of a provider identity by email with every other change of the account.
-- email_verified and has_password are read under the same lock, before the link marks the address verified.
SELECT status, is_platform_admin, is_system_admin, email,
       (email_verified_at IS NOT NULL)::boolean AS email_verified, (password_hash IS NOT NULL)::boolean AS has_password
FROM users
WHERE id = @id
FOR UPDATE;

-- name: ClearPassword :exec
-- The password of an account whose address nobody had proved: the provider sign-in proves it now.
UPDATE users
SET password_hash = NULL, password_must_change = false, password_changed_at = NULL, updated_at = now()
WHERE id = @id;
