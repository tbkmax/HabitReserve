#!/usr/bin/env bash
# Run as root on the VM after copying deploy_cd.sh to /tmp.
set -Eeuo pipefail
umask 077
[[ $(id -u) == 0 ]] || { echo 'Run with sudo.' >&2; exit 1; }
repo=${1:?Pass the lowercase GitHub owner/repository}
[[ "$repo" =~ ^[a-z0-9_.-]+/[a-z0-9_.-]+$ ]] || {
  echo 'Use a lowercase GitHub owner/repository.' >&2; exit 1;
}
test -f /opt/habitreserve/bootstrap.complete && test -f /opt/habitreserve/activation.complete
test -x /opt/habitreserve/oci-sdk/bin/python
install -m 0700 /tmp/habitreserve-deploy-cd.sh /usr/local/sbin/habitreserve-deploy-cd
printf '%s\n' "$repo" > /etc/habitreserve-cd-repo
chmod 0600 /etc/habitreserve-cd-repo
cat > /etc/systemd/system/habitreserve-cd.service <<'UNIT'
[Unit]
Description=Deploy selected HabitReserve application images
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/habitreserve-deploy-cd
TimeoutStartSec=900
UNIT
cat > /etc/systemd/system/habitreserve-cd.timer <<'UNIT'
[Unit]
Description=Check for a selected HabitReserve application revision

[Timer]
OnBootSec=2min
OnCalendar=*:0/15
Persistent=true
Unit=habitreserve-cd.service

[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload
systemctl enable --now habitreserve-cd.timer
echo 'CD timer installed. Check systemctl list-timers habitreserve-cd.timer.'
