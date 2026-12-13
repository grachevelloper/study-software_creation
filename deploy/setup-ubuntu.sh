#!/usr/bin/env bash
# Run from the Ubuntu console as root. Does not enable SSH restrictions or UFW.
set -euo pipefail
[[ $(id -u) == 0 ]] || { echo 'Run with sudo from the VM console' >&2; exit 1; }
# shellcheck source=/dev/null
. /etc/os-release
[[ $ID == ubuntu && $VERSION_ID == 24.04 ]] || { echo 'Ubuntu 24.04 is required' >&2; exit 1; }
apt-get update
apt-get install -y ca-certificates curl openssl make ufw openssh-server unattended-upgrades prometheus prometheus-node-exporter
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
arch=$(dpkg --print-architecture)
echo "deb [arch=$arch signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable" > /etc/apt/sources.list.d/docker.list
apt-get update
apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
systemctl enable --now docker ssh
if ! id deploy >/dev/null 2>&1; then adduser --disabled-password --gecos '' deploy; fi
usermod -aG sudo deploy
install -d -o deploy -g deploy -m 0750 /opt/markdown-notes
cat > /etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
EOF
echo 'Install deploy public key, verify SSH, then follow docs/DEPLOYMENT.md to enable UFW and SSH hardening.'
