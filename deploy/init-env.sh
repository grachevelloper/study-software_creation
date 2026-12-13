#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -e .env ]]; then echo '.env already exists; refusing to overwrite' >&2; exit 1; fi
umask 077
admin_password=$(openssl rand -hex 24)
app_password=$(openssl rand -hex 24)
secret=$(openssl rand -hex 32)
cat > .env <<EOF
POSTGRES_PASSWORD=$admin_password
APP_DB_PASSWORD=$app_password
DATABASE_URL=postgres://notes:$app_password@db:5432/notes?sslmode=disable
JWT_SECRET=$secret
HTTP_PORT=8080
SECURE_COOKIES=false
RATE_LIMIT_PER_MINUTE=120
APP_IMAGE=markdown-notes:local
ADMIN_LOGINS=
GRAFANA_ADMIN_PASSWORD=$(openssl rand -hex 24)
GRAFANA_PORT=3000
PROMETHEUS_PORT=9090
EOF
chmod 600 .env
echo 'Created .env with unique secrets (mode 600).'
