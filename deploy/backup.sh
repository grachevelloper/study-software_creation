#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
docker_cmd=(docker)
if [[ ${USE_SUDO:-false} == true ]]; then docker_cmd=(sudo -n docker); fi
backup_dir=${BACKUP_DIR:-/var/backups/markdown-notes}
install -d -m 700 "$backup_dir"
exec 9>"$backup_dir/.lock"
flock -n 9 || { echo 'Another backup is running' >&2; exit 1; }
archive="$backup_dir/notes-$(date -u +%Y%m%dT%H%M%SZ).dump"
partial="$archive.partial"
trap 'rm -f -- "$partial"' EXIT
"${docker_cmd[@]}" compose exec -T db pg_dump -U notes -d notes -Fc > "$partial"
"${docker_cmd[@]}" compose exec -T db pg_restore --list < "$partial" > /dev/null
mv -- "$partial" "$archive"
# An external copy is required before local retention is applied.
if [[ -n ${BACKUP_REMOTE:-} ]]; then
  scp -q -- "$archive" "$BACKUP_REMOTE/"
fi
find "$backup_dir" -maxdepth 1 -type f -name 'notes-*.dump' -mtime +6 -delete
echo "Backup verified: $archive"
