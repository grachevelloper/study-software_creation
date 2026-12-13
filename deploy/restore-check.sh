#!/usr/bin/env bash
# Restores into an isolated verification DB; never overwrites the active notes DB.
set -euo pipefail
cd "$(dirname "$0")/.."
archive=${1:?Usage: bash deploy/restore-check.sh /path/to/notes.dump}
[[ -f $archive ]] || { echo 'Archive not found' >&2; exit 1; }
restore_db="notes_restore_$(date -u +%s)_$RANDOM"
cleanup() { docker compose exec -T db dropdb -U postgres --if-exists "$restore_db"; }
trap cleanup EXIT
docker compose exec -T db createdb -U postgres -O notes "$restore_db"
docker compose exec -T db pg_restore --exit-on-error --no-owner -U notes -d "$restore_db" < "$archive"
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U notes -d "$restore_db" \
  -c 'SELECT count(*) AS restored_notes FROM notes_data.notes; SELECT count(*) AS restored_users FROM auth.users;'
echo 'Archive restored into an isolated database successfully.'
