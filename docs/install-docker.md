# Installing Proreta on one server with Docker

This guide installs Proreta on a single Linux server (a VPS) with Docker Compose. It starts everything Proreta needs: PostgreSQL 16, the backend processes, the web app and [Caddy](https://caddyserver.com), which gets and renews the TLS certificate. The files are in [deploy/compose](../deploy/compose/).

One server is one point of failure. When the server is down, no checks run and no alerts are sent. Watch the server from outside, or install on [Kubernetes](install.md) if you need several replicas.

## Before you start
- A server with `amd64` or `arm64` and a public address. An idle installation used about 350 MB of memory in our test. The database grows with the number of monitors.
- Docker Engine with the Compose plugin 2.23.1 or newer (`docker compose version`), `git` and `openssl`.
- A host name, for example `proreta.example.com`, with an `A` record that points to the server.
- Ports 80 and 443 open from the internet. Caddy needs them to get the certificate, and no other program may use them.

Do not add an `AAAA` record. Docker hides the address of IPv6 clients by default, so all of them would share one sign-in rate limit.

Docker opens published ports past `ufw`. The Compose file publishes ports 80 and 443 only. PostgreSQL and the metrics ports are not reachable from outside.

## Install
Replace `X.Y.Z` with a [release](https://github.com/proreta-io/proreta/releases) that contains `deploy/compose`.

1. Get the files:
   ```sh
   git clone --depth 1 --branch vX.Y.Z https://github.com/proreta-io/proreta.git
   cd proreta/deploy/compose
   ```
2. Write the settings. The script creates `.env` with new secrets and prints the first password once:
   ```sh
   ./setup.sh proreta.example.com X.Y.Z
   ```
3. Start:
   ```sh
   docker compose up -d
   ```
4. Open `https://proreta.example.com` and sign in as `admin` with the printed password. Proreta asks for a new password.
5. Copy `.env` to a safe place away from the server. Its keys decrypt the channel secrets in the database. **Without `.env` a database backup is not complete.**

The containers start again after a reboot. `docker compose ps -a` shows `bootstrap` and `migrate` as `Exited (0)`: they run once at each start and stop.

## Settings
Edit `.env`, then run `docker compose up -d`.

| Variable | Meaning |
|---|---|
| `PRORETA_DOMAIN` | The host name, without `https://` |
| `PRORETA_VERSION` | The release of the images |
| `PRORETA_BLOCKED_CIDRS` | Address ranges that checks and webhooks must not reach, separated by commas. Private ranges are always blocked. Add the public address of the server, for example `203.0.113.10/32`, if people you do not trust can create monitors |
| `COMPOSE_PROFILES=specula` | Starts the gateway for [Specula executors](runbooks/specula.md), which check services in other networks |
| `PRORETA_MCP_ENABLED=true` | Turns on the [MCP endpoint](mcp.md) |
| `PRORETA_OAUTH_GOOGLE_CLIENT_ID`, `PRORETA_OAUTH_GOOGLE_CLIENT_SECRET` | [Sign-in with Google](runbooks/oauth.md) |
| `PRORETA_OAUTH_GITHUB_CLIENT_ID`, `PRORETA_OAUTH_GITHUB_CLIENT_SECRET` | [Sign-in with GitHub](runbooks/oauth.md) |
| `PRORETA_OAUTH_ALLOWED_DOMAINS` | Google Workspace domains that may sign in, separated by commas |
| `PRORETA_PASSWORD_LOGIN_ENABLED=false` | Allows OAuth sign-in only |

Only the variables in this table and in the generated `.env` have an effect. Put a value that contains `$` in single quotes. Do not change the database passwords and the `*_KEYS` values of a running installation.

Outgoing email is set in the app, under **Admin → Email** ([email](runbooks/email.md)). [Custom status page domains](runbooks/custom-domains.md) are not part of this setup.

## Back up
Run this every day, for example from `cron`, and copy the file away from the server. Use the full path of your `deploy/compose` directory. A failed run keeps the previous file.
```sh
cd /path/to/proreta/deploy/compose && umask 077 &&
  docker compose exec -T postgres pg_dump -U postgres -Fc proreta > proreta.dump.tmp &&
  mv proreta.dump.tmp proreta.dump
```

## Restore
On a new server, or after `docker compose down -v`, use the same release and the saved `.env`. The database must be empty.
```sh
docker compose up -d --wait postgres
docker compose run --rm bootstrap
docker compose exec -T postgres pg_restore -U postgres -d proreta --exit-on-error < proreta.dump
docker compose up -d
```

## Upgrade
1. Read the release notes and [back up](#back-up). Migrations are forward-only, so the backup is the only way back.
2. Get the new files:
   ```sh
   git fetch --depth 1 origin tag vX.Y.Z
   git checkout vX.Y.Z
   ```
3. Set `PRORETA_VERSION=X.Y.Z` in `.env`.
4. Apply the migrations while the old version still runs. If this fails, stop here: nothing was replaced.
   ```sh
   docker compose pull
   docker compose run --rm migrate
   ```
5. Replace the containers. The restart makes Caddy read a changed `Caddyfile`. The app is unavailable for some seconds.
   ```sh
   docker compose up -d
   docker compose restart caddy
   ```

Never set an older version than the database has: the processes refuse to start. PostgreSQL stays on major version 16, because a newer major version cannot read the data directory.

## Reset the admin password
```sh
docker run --rm -it ghcr.io/proreta-io/proreta-backend:X.Y.Z /app/proretactl hashpw
```
Put the printed hash into `PRORETA_ADMIN_PASSWORD_HASH` in `.env`, in single quotes, and run `docker compose up -d`.

## Uninstall
`docker compose down` removes the containers and keeps the data. **`docker compose down -v` also deletes the database and the certificates.**

## Troubleshooting
- **The browser shows a certificate error.** Read `docker compose logs caddy`. The usual causes are a DNS record that does not point to the server and a closed port 80 or 443.
- **`502` after the start.** Wait some seconds. If it stays, `docker compose ps -a` shows the failed container and `docker compose logs <service>` the reason.
- **`bootstrap` fails with `password authentication failed`.** The data volume belongs to another `.env`. Put the saved `.env` back.
- **`run ./setup.sh first`.** There is no `.env` in the current directory.
