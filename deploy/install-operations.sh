#!/usr/bin/env bash
set -euo pipefail
[[ $(id -u) == 0 ]] || { echo 'Run with sudo' >&2; exit 1; }
cd "$(dirname "$0")/.."
install -m 0644 deploy/prometheus/prometheus.yml /etc/prometheus/prometheus.yml
install -m 0644 deploy/prometheus/alerts.yml /etc/prometheus/alerts.yml
cat > /etc/default/prometheus <<'EOF'
ARGS="--config.file=/etc/prometheus/prometheus.yml --storage.tsdb.path=/var/lib/prometheus/metrics2 --storage.tsdb.retention.time=7d --web.listen-address=127.0.0.1:9090"
EOF
cat > /etc/default/prometheus-node-exporter <<'EOF'
ARGS="--web.listen-address=127.0.0.1:9100"
EOF
promtool check config /etc/prometheus/prometheus.yml
promtool check rules /etc/prometheus/alerts.yml
install -m 0644 deploy/systemd/markdown-notes-backup.service deploy/systemd/markdown-notes-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now prometheus prometheus-node-exporter markdown-notes-backup.timer
systemctl restart prometheus prometheus-node-exporter
echo 'Monitoring and the backup timer are active on this Ubuntu host.'
