#!/usr/bin/env bash
# Execute on the target server in the unpacked project directory.
set -euo pipefail
cd "$(dirname "$0")/.."
image=${1:?Usage: bash deploy/release.sh ghcr.io/owner/image@sha256:digest}
[[ $image =~ ^ghcr\.io/[a-z0-9._/-]+@sha256:[a-f0-9]{64}$ || $image =~ ^markdown-notes:[a-zA-Z0-9._-]+$ ]] || { echo 'Use a digest-pinned GHCR image or a local test tag' >&2; exit 1; }
[[ -f .env ]] || { echo 'Initialize protected .env on the server first' >&2; exit 1; }
umask 077
docker_cmd=(docker)
if [[ ${USE_SUDO:-false} == true ]]; then docker_cmd=(sudo -n docker); fi
exec 8>.release.lock
flock -n 8 || { echo 'Another release is running' >&2; exit 1; }
cp -- .env .env.rollback
rollback() {
  result=$?
  trap - ERR
  cp -- .env.rollback .env
  "${docker_cmd[@]}" compose up -d --no-build --wait --wait-timeout 180 || true
  echo 'Release failed; previous image restored. Check schema compatibility before manual retry.' >&2
  exit "$result"
}
trap rollback ERR
if [[ -n $("${docker_cmd[@]}" compose ps -q db) ]]; then
  BACKUP_DIR=${BACKUP_DIR:-/var/backups/markdown-notes} bash deploy/backup.sh
fi
if grep -q '^APP_IMAGE=' .env; then sed -i "s|^APP_IMAGE=.*|APP_IMAGE=$image|" .env; else printf '\nAPP_IMAGE=%s\n' "$image" >>.env; fi
if [[ $image == ghcr.io/* ]]; then "${docker_cmd[@]}" compose pull app; fi
"${docker_cmd[@]}" compose config --quiet
"${docker_cmd[@]}" compose up -d --no-build --wait --wait-timeout 180
"${docker_cmd[@]}" compose exec -T app smoke http://nginx:8080
"${docker_cmd[@]}" compose exec -T nginx wget -q -O /dev/null http://app:8080/metrics
trap - ERR
echo 'Release passed readiness, functional smoke and metrics checks.'
