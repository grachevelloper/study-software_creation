#!/usr/bin/env bash
# Verify the release state machine using a deterministic Docker adapter.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/deploy" "$work/bin"
cp deploy/release.sh "$work/deploy/"
printf 'APP_IMAGE=markdown-notes:previous\n' > "$work/.env"
cat > "$work/bin/docker" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> docker-calls.log
if [[ $* == 'compose ps -q db' ]]; then exit 0; fi
if [[ $* == 'compose up '* ]] && grep -q '^APP_IMAGE=markdown-notes:test-bad$' .env; then exit 1; fi
MOCK
chmod +x "$work/bin/docker"
cd "$work"
export PATH="$work/bin:$PATH"
bash deploy/release.sh markdown-notes:test-good
grep -q '^APP_IMAGE=markdown-notes:test-good$' .env
grep -q 'compose exec -T app smoke' docker-calls.log
grep -q 'compose exec -T nginx wget' docker-calls.log
if bash deploy/release.sh markdown-notes:test-bad; then echo 'Broken release was accepted' >&2; exit 1; fi
grep -q '^APP_IMAGE=markdown-notes:test-good$' .env
echo "Release state machine passed: post-deploy checks and failed-release rollback ($root)."
