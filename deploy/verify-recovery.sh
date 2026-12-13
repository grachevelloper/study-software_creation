#!/usr/bin/env bash
# Non-destructive integration check for a running local Compose stack.
set -euo pipefail
cd "$(dirname "$0")/.."
probe_id=$(openssl rand -hex 16)
user_id="recovery-$probe_id"
restore_db="notes_restore_$probe_id"
restore_app="notes-restore-$probe_id"
backup_dir=$(mktemp -d)
cleanup() {
  docker rm -f "$restore_app" >/dev/null 2>&1 || true
  docker compose exec -T db dropdb -U postgres --if-exists "$restore_db" >/dev/null 2>&1 || true
  docker compose exec -T db psql -v ON_ERROR_STOP=1 -U notes -d notes --set=user_id="$user_id" <<'SQL' >/dev/null
DELETE FROM auth.users WHERE id=:'user_id';
SQL
  rm -f -- "$backup_dir"/*.dump "$backup_dir"/.lock
  rmdir -- "$backup_dir"
}
trap cleanup EXIT
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U notes -d notes --set=user_id="$user_id" --set=note_id="$probe_id" <<'SQL' >/dev/null
INSERT INTO auth.users(id,login,display_name,password_hash) VALUES(:'user_id',substr(:'user_id',1,40),'Recovery probe','disabled');
INSERT INTO notes_data.notes(id,owner_user_id,title,markdown,revision,updated_by_user_id,expired_at)
VALUES(:'note_id',:'user_id','Recovery probe','persistent recovery check',1,:'user_id',now()+interval '7 days');
SQL
base_url=${BASE_URL:-http://127.0.0.1:8080}
before=$(curl -fsS "$base_url/api/notes/$probe_id")
docker compose up -d --force-recreate --wait --wait-timeout 60 db
for _ in {1..30}; do
  if curl -fsS "$base_url/healthz" >/dev/null 2>&1; then break; fi
  sleep 1
done
after=$(curl -fsS "$base_url/api/notes/$probe_id")
[[ $before == "$after" ]] || { echo 'Persistence check failed' >&2; exit 1; }
BACKUP_DIR="$backup_dir" bash deploy/backup.sh
archive=$(find "$backup_dir" -maxdepth 1 -name '*.dump' -print -quit)
bash deploy/restore-check.sh "$archive"
# Keep a second restored DB alive for HTTP verification through the existing Nginx network.
docker compose exec -T db createdb -U postgres -O notes "$restore_db"
docker compose exec -T db pg_restore --exit-on-error --no-owner -U notes -d "$restore_db" < "$archive"
docker compose run -d --no-deps --name "$restore_app" app sh -c \
  'export DATABASE_URL="${DATABASE_URL%/notes?sslmode=disable}/$1?sslmode=disable"; exec markdown-notes' sh "$restore_db" >/dev/null
nginx_id=$(docker compose ps -q nginx)
for _ in {1..30}; do
  if docker exec "$nginx_id" wget -q -O /dev/null "http://$restore_app:8080/healthz"; then break; fi
  sleep 1
done
restored=$(docker exec "$nginx_id" wget -q -O - "http://$restore_app:8080/api/notes/$probe_id")
[[ $before == "$restored" ]] || { echo 'Restored application content differs' >&2; exit 1; }
echo 'RECOVERY CHECK PASSED: volume persistence, verified dump, isolated restore and application HTTP read.'
