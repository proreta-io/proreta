#!/usr/bin/env bash
# Starts deploy/compose on https://localhost in a temporary directory and a separate Compose project,
# checks every route through Caddy, then removes it. Needs Docker and the free ports 80 and 443.
#   scripts/compose-smoke.sh <version>   an image tag that exists locally or in the registry
set -euo pipefail

cd "$(dirname "$0")/.."
version=${1:?usage: $0 <version>}

dir=$(mktemp -d)
export COMPOSE_PROJECT_NAME=proreta-smoke COMPOSE_PROFILES=specula
cleanup() {
  code=$?
  set +e
  cd "$dir"
  if [ "$code" != 0 ]; then docker compose ps -a; docker compose logs --tail 40; fi
  docker compose down -v --remove-orphans >/dev/null 2>&1 || true
  rm -rf "$dir"
  exit "$code"
}
trap cleanup EXIT

cp deploy/compose/{compose.yaml,Caddyfile,setup.sh} "$dir"
cd "$dir"
password=$(./setup.sh localhost "$version" | sed -n 's/^ *password: //p')
[ -n "$password" ]
if ./setup.sh localhost "$version" 2>/dev/null; then echo "setup.sh replaced an existing .env" >&2; exit 1; fi
docker compose up -d

# expect <status> <text in the body> <path> [curl arguments]
expect() {
  want=$1 text=$2 path=$3
  shift 3
  for _ in $(seq 1 40); do
    got=$(curl -sk -o body -w '%{http_code}' "$@" "https://localhost$path" || true)
    if [ "$got" = "$want" ] && grep -qi -- "$text" body; then echo "ok $path $got"; return; fi
    sleep 1
  done
  echo "$path: got $got, want $want with '$text' in the body:" >&2
  head -c 500 body >&2
  exit 1
}

expect 200 '"version"' /api/v1/health
expect 200 '<div id="root"' /
expect 404 '' /status/no-such-page
expect 401 '' /specula/v1/schedule
expect 200 '' /api/v1/auth/login -H 'Content-Type: application/json' -d "{\"login\":\"admin\",\"password\":\"$password\"}"

# worker and jobs have no route: they must still run, without a restart, after the checks above.
for s in worker jobs; do
  id=$(docker compose ps -q "$s")
  [ "$(docker inspect -f '{{.State.Running}} {{.RestartCount}}' "$id")" = "true 0" ] || { echo "$s is not stable" >&2; exit 1; }
done

# A second start (as after an upgrade) runs bootstrap and migrate again on a ready database.
docker compose up -d --force-recreate
expect 200 '"version"' /api/v1/health
echo "compose-smoke: ok"
