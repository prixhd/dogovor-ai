#!/bin/bash
# One-time setup of an Ubuntu 24.04 server for договор.ai. Run as root:
#   SSH_PUBKEY="ssh-ed25519 AAAA… you@laptop" bash server-setup.sh
# Safe to run again. DRY_RUN=1 prints the steps without changing anything.
#
# Result: user `deploy` (SSH key only, in the docker group: runs the site),
# user `ops` (same key, sudo: server maintenance), root and password logins
# off, firewall with 22/80/443, fail2ban for SSH, automatic security updates
# with a reboot at 04:30 when the kernel needs it, Docker with the compose
# plugin, /opt/dogovor for the code, swap.
set -euo pipefail

DEPLOY_USER=${DEPLOY_USER:-deploy}
ADMIN_USER=${ADMIN_USER:-ops}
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
run env DEBIAN_FRONTEND=noninteractive apt-get install -yq ca-certificates curl git python3 ufw fail2ban unattended-upgrades
write /etc/apt/apt.conf.d/20auto-upgrades 'APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";'
# Kernel and libc fixes apply only after a reboot: at 04:30, after the 03:00
# backup; containers come back by themselves (restart: unless-stopped).
write /etc/apt/apt.conf.d/52dogovor-reboot 'Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "04:30";'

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

# Adds the key to a user's authorized_keys unless it is there already (other
# keys, such as the restricted CI deploy key, are kept).
add_key() { # user
  local f="/home/$1/.ssh/authorized_keys"
  run install -d -m 700 -o "$1" -g "$1" "/home/$1/.ssh"
  if [ "${DRY_RUN:-0}" = 1 ]; then echo "+ add key to $f"; return; fi
  touch "$f"
  grep -qxF "$SSH_PUBKEY" "$f" || printf '%s\n' "$SSH_PUBKEY" >> "$f"
  chown "$1:$1" "$f"
  chmod 600 "$f"
}

echo "== User $DEPLOY_USER (runs the site) and $ADMIN_USER (sudo) with SSH key"
id "$DEPLOY_USER" >/dev/null 2>&1 || run adduser --disabled-password --gecos "" "$DEPLOY_USER"
run usermod -aG docker "$DEPLOY_USER"
add_key "$DEPLOY_USER"
id "$ADMIN_USER" >/dev/null 2>&1 || run adduser --disabled-password --gecos "" "$ADMIN_USER"
run usermod -aG sudo "$ADMIN_USER"
# No password exists to type (key-only login), so sudo does not ask for one.
write "/etc/sudoers.d/90-$ADMIN_USER" "$ADMIN_USER ALL=(ALL) NOPASSWD:ALL"
run chmod 440 "/etc/sudoers.d/90-$ADMIN_USER"
run visudo -cf "/etc/sudoers.d/90-$ADMIN_USER"
add_key "$ADMIN_USER"

echo "== SSH: keys only, no root login"
# sshd keeps the FIRST value it reads and reads this folder in name order;
# cloud images ship 50-cloud-init.conf with PasswordAuthentication yes.
run rm -f /etc/ssh/sshd_config.d/99-dogovor.conf
write /etc/ssh/sshd_config.d/00-dogovor.conf 'PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
MaxAuthTries 3'
run sshd -t
run systemctl reload ssh
if [ "${DRY_RUN:-0}" != 1 ]; then
  eff=$(sshd -T 2>/dev/null)
  for want in "passwordauthentication no" "kbdinteractiveauthentication no" "permitrootlogin no"; do
    grep -qx "$want" <<<"$eff" || { echo "sshd still has '${want% *}' not set to no: check /etc/ssh/sshd_config*" >&2; exit 1; }
  done
fi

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

Done. Next (see docs/runbook.md):
  1. Check you can log in: ssh $DEPLOY_USER@<server> and ssh $ADMIN_USER@<server>, sudo -v
     (keep this root session open until both work)
  2. Add a read-only deploy key of this server to the GitHub repository and clone into $APP_DIR
  3. Put .env (DOMAIN, POSTGRES_PASSWORD, keys) and certs/ into $APP_DIR
  4. cd $APP_DIR && infra/deploy.sh
EOF
