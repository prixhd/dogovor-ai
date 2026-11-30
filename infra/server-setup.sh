#!/bin/bash
# One-time setup of an Ubuntu 24.04 server for договор.ai. Run as root:
#   SSH_PUBKEY="ssh-ed25519 AAAA… you@laptop" bash server-setup.sh
# Safe to run again. DRY_RUN=1 prints the steps without changing anything.
#
# Result: user `deploy` (SSH key only, in the docker group), root and password
# logins off, firewall with 22/80/443, fail2ban for SSH, automatic security
# updates, Docker with the compose plugin, /opt/dogovor for the code, swap.
set -euo pipefail

DEPLOY_USER=${DEPLOY_USER:-deploy}
APP_DIR=${APP_DIR:-/opt/dogovor}
SWAP_GB=${SWAP_GB:-2}

run() {
  if [ "${DRY_RUN:-0}" = 1 ]; then echo "+ $*"; else "$@"; fi
}
write() { # path, content: writes a config file (shown in dry run)
  if [ "${DRY_RUN:-0}" = 1 ]; then echo "+ write $1"; else printf '%s\n' "$2" > "$1"; fi
}

[ "${DRY_RUN:-0}" = 1 ] || [ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
[ -n "${SSH_PUBKEY:-}" ] || { echo "set SSH_PUBKEY to the public key that will log in as $DEPLOY_USER" >&2; exit 1; }

echo "== Packages and security updates"
run apt-get update -q
run env DEBIAN_FRONTEND=noninteractive apt-get upgrade -yq
run env DEBIAN_FRONTEND=noninteractive apt-get install -yq ca-certificates curl git ufw fail2ban unattended-upgrades
write /etc/apt/apt.conf.d/20auto-upgrades 'APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";'

echo "== Docker (official repository)"
if ! command -v docker >/dev/null 2>&1; then
  run install -m 0755 -d /etc/apt/keyrings
  run curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  run chmod a+r /etc/apt/keyrings/docker.asc
  # shellcheck disable=SC1091
  codename=$(. /etc/os-release && echo "${VERSION_CODENAME:-noble}")
  write /etc/apt/sources.list.d/docker.list "deb [arch=$(dpkg --print-architecture 2>/dev/null || echo amd64) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $codename stable"
  run apt-get update -q
  run env DEBIAN_FRONTEND=noninteractive apt-get install -yq docker-ce docker-ce-cli containerd.io docker-compose-plugin
fi
write /etc/docker/daemon.json '{ "log-driver": "json-file", "log-opts": { "max-size": "10m", "max-file": "5" } }'
run systemctl enable --now docker

echo "== User $DEPLOY_USER with SSH key"
id "$DEPLOY_USER" >/dev/null 2>&1 || run adduser --disabled-password --gecos "" "$DEPLOY_USER"
run usermod -aG docker "$DEPLOY_USER"
run install -d -m 700 -o "$DEPLOY_USER" -g "$DEPLOY_USER" "/home/$DEPLOY_USER/.ssh"
write "/home/$DEPLOY_USER/.ssh/authorized_keys" "$SSH_PUBKEY"
run chown "$DEPLOY_USER:$DEPLOY_USER" "/home/$DEPLOY_USER/.ssh/authorized_keys"
run chmod 600 "/home/$DEPLOY_USER/.ssh/authorized_keys"

echo "== SSH: keys only, no root login"
write /etc/ssh/sshd_config.d/99-dogovor.conf 'PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
MaxAuthTries 3'
run sshd -t
run systemctl reload ssh

echo "== Firewall (Docker publishes only 80/443 of Caddy)"
run ufw default deny incoming
run ufw default allow outgoing
run ufw allow 22/tcp
run ufw allow 80/tcp
run ufw allow 443/tcp
run ufw allow 443/udp
run ufw --force enable

echo "== fail2ban for SSH"
write /etc/fail2ban/jail.d/sshd.local '[sshd]
enabled = true
maxretry = 5
bantime = 1h'
run systemctl enable --now fail2ban
run systemctl restart fail2ban

echo "== Swap (LibreOffice for PDF needs memory)"
if ! swapon --show 2>/dev/null | grep -q .; then
  run fallocate -l "${SWAP_GB}G" /swapfile
  run chmod 600 /swapfile
  run mkswap /swapfile
  run swapon /swapfile
  if ! grep -q '/swapfile' /etc/fstab 2>/dev/null; then
    run sh -c "echo '/swapfile none swap sw 0 0' >> /etc/fstab"
  fi
fi

echo "== App folder"
run install -d -m 750 -o "$DEPLOY_USER" -g "$DEPLOY_USER" "$APP_DIR"

cat <<EOF

Done. Next (as $DEPLOY_USER, see docs/runbook.md):
  1. Check you can log in: ssh $DEPLOY_USER@<server>   (keep this root session open until it works)
  2. Add a read-only deploy key of this server to the GitHub repository and clone into $APP_DIR
  3. Put .env (DOMAIN, POSTGRES_PASSWORD, keys) and certs/ into $APP_DIR
  4. cd $APP_DIR && infra/deploy.sh
EOF
