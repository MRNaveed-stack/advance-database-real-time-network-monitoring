#!/usr/bin/env bash
set -euo pipefail

if [[ "$(id -u)" -ne 0 ]]; then
  echo 'Run this installer through sudo.' >&2
  exit 2
fi

if [[ ! -f /etc/netplan/00-installer-config.yaml ]]; then
  echo 'Expected Ubuntu installer netplan file was not found; no network change made.' >&2
  exit 3
fi
if ! ip -4 -o addr show dev enp0s8 | grep -qE 'inet 10\.0\.3\.'; then
  echo 'NAT interface enp0s8 does not have its expected DHCP address; no network change made.' >&2
  exit 4
fi

backup="/root/rms-local-backup-$(date +%Y%m%d%H%M%S)"
install -d -m 0700 "$backup"
cp -a /etc/netplan "$backup/"
if [[ -f /etc/apt/sources.list.d/cdrom.sources ]]; then
  cp -a /etc/apt/sources.list.d/cdrom.sources "$backup/cdrom.sources"
fi

cat > /etc/netplan/99-rms-hostonly.yaml <<'YAML'
network:
  version: 2
  ethernets:
    enp0s3:
      dhcp4: false
      addresses:
        - 192.168.56.10/24
YAML
chmod 0600 /etc/netplan/99-rms-hostonly.yaml
if ! netplan generate; then
  rm -f /etc/netplan/99-rms-hostonly.yaml
  echo 'Netplan rejected the host-only override; it was removed.' >&2
  exit 5
fi

if [[ -f /etc/apt/sources.list.d/cdrom.sources ]]; then
  mv /etc/apt/sources.list.d/cdrom.sources /etc/apt/sources.list.d/cdrom.sources.disabled
fi

if ! getent group rmsagent >/dev/null; then groupadd --system rmsagent; fi
if ! id rmsagent >/dev/null 2>&1; then useradd --system --gid rmsagent --home-dir /nonexistent --shell /usr/sbin/nologin rmsagent; fi
if getent group adm >/dev/null; then usermod -a -G adm rmsagent; fi
install -d -o rmsagent -g rmsagent -m 0750 /var/lib/rms-agent
install -d -o root -g rmsagent -m 0750 /etc/rms-agent
install -o root -g root -m 0755 /tmp/rms-agent /usr/local/bin/rms-agent
install -o root -g root -m 0644 /tmp/rms-agent.service /etc/systemd/system/rms-agent.service
install -o root -g rmsagent -m 0600 /tmp/rms-runtime.env /etc/rms-agent/runtime.env
systemctl daemon-reload
systemctl enable --now rms-agent

rm -f /tmp/rms-agent /tmp/rms-agent.service /tmp/rms-runtime.env
nohup sh -c 'sleep 10; /usr/sbin/netplan apply' </dev/null >/dev/null 2>&1 &
echo 'RMS agent is installed and enabled. Host-only address change is scheduled; NAT DHCP remains configured on enp0s8.'
