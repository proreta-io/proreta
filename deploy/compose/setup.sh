#!/usr/bin/env bash
# Writes .env (settings and generated secrets) for compose.yaml and prints the first password.
#   ./setup.sh <domain> <version>     for example: ./setup.sh proreta.example.com X.Y.Z
set -euo pipefail

cd "$(dirname "$0")"

domain=${1:-}
version=${2:-}
if ! [[ $domain =~ ^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$ && $version =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]*$ ]]; then
  echo "usage: $0 <domain> <version>   (a lowercase host name without https://, a release without the v)" >&2
  exit 2
fi
# The keys in .env decrypt data in the database, so an existing file is never replaced.
if [ -e .env ]; then
  echo ".env exists; edit it instead (its keys cannot be generated again)" >&2
  exit 1
fi

key() { openssl rand -base64 32; }

password=$(openssl rand -hex 12)
hash=$(printf '%s\n' "$password" |
  docker run --rm -i "ghcr.io/proreta-io/proreta-backend:$version" /app/proretactl hashpw)

umask 077
# Written in one step, so an interrupted run leaves no half-written .env.
cat >.env.tmp <<ENV
# Settings and secrets of this installation. Keep a copy away from the server: the database backup
# is not enough without the keys below.
PRORETA_DOMAIN='$domain'
PRORETA_VERSION='$version'

POSTGRES_PASSWORD='$(openssl rand -hex 32)'
DB_OWNER_PASSWORD='$(openssl rand -hex 32)'
DB_API_PASSWORD='$(openssl rand -hex 32)'
DB_WORKER_PASSWORD='$(openssl rand -hex 32)'
DB_STATUSPAGE_PASSWORD='$(openssl rand -hex 32)'

PRORETA_ADMIN_LOGIN='admin'
PRORETA_ADMIN_PASSWORD_HASH='$hash'
PRORETA_ENCRYPTION_KEYS='{"k1":"$(key)"}'
PRORETA_ENCRYPTION_ACTIVE_KEY_ID='k1'
PRORETA_REQUEST_KEYS='{"r1":"$(key)"}'
PRORETA_REQUEST_ACTIVE_KEY_ID='r1'
PRORETA_STATUSPAGE_COOKIE_KEY='$(key)'
ENV
mv .env.tmp .env

cat <<MSG
Wrote $PWD/.env

First sign-in at https://$domain
  login:    admin
  password: $password
The password is not stored anywhere. Proreta asks for a new one at the first sign-in.

Start: docker compose up -d
MSG
