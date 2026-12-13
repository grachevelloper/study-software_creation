#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
directory=${1:-.tools/tls}
[[ ! -e $directory/server.key ]] || { echo 'Certificate already exists; refusing to overwrite' >&2; exit 1; }
umask 077
mkdir -p "$directory"
openssl req -x509 -newkey rsa:3072 -nodes -days 14 \
  -keyout "$directory/server.key" -out "$directory/server.crt" \
  -subj '/CN=localhost' -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1'
chmod 644 "$directory/server.crt"
echo 'Local test certificate created. Use a trusted CA certificate for a public domain.'
