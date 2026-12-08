#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo 'Use sudo bash scripts/install.sh' >&2; exit 1; }
BASE="$(cd "$(dirname "$0")/.." && pwd)"
[[ $(uname -m) == aarch64 ]] || { echo 'Este instalador binário é para Raspberry Pi OS 64-bit (aarch64).' >&2; exit 1; }
[[ -f /etc/wireguard/wg0.conf && -f /etc/tor/torrc && -f /etc/torwg/config.env ]] || { echo 'Gateway WireGuard→Tor anterior não encontrado. Instale e audite primeiro o pacote torwg-pi.' >&2; exit 1; }
[[ -f "$BASE/torgate-linux-arm64" ]] || { echo 'Binário ARM64 ausente.' >&2; exit 1; }
if [[ "${TG_FORCE:-0}" != "1" && "${TG_NONINTERACTIVE:-0}" != "1" ]]; then
  if [[ -f /etc/wireguard/wg-admin.conf || -e /etc/systemd/system/tor-gate.service || -e /usr/local/sbin/tor-gate-peer ]]; then
    echo 'Instalação anterior detectada. Para reinstalar/atualizar preservando dados, execute com TG_FORCE=1.'
    echo 'Exemplo: sudo TG_FORCE=1 bash scripts/install.sh'
    exit 1
  fi
  printf '\nTorGate instalará HTTPS + WireGuard administrativo UDP 51821 e reiniciará o serviço Tor para habilitar ControlPort.\nO acesso remoto por SSH pode ser afetado por alterações existentes em sua rede.\nDigite INSTALAR para prosseguir: '
  read -r consent
  [[ "$consent" == INSTALAR ]] || { echo 'Abortado.'; exit 1; }
fi
command -v openssl >/dev/null || { echo 'openssl não instalado; use apt install openssl'; exit 1; }
apt-get update
apt-get install -y wireguard-tools tor nftables qrencode python3 sudo openssl sqlite3
install -d -m 700 /etc/tor-gate /var/lib/tor-gate /var/backups/tor-gate
backup="/var/backups/tor-gate/preinstall-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -m 700 "$backup"
cp -a /etc/tor/torrc /etc/wireguard/wg0.conf "$backup/"
[[ -f /etc/torwg/firewall.nft ]] && cp -a /etc/torwg/firewall.nft "$backup/"
getent group debian-tor >/dev/null || { echo 'Grupo debian-tor não localizado; revise instalação Tor.'; exit 1; }
if ! id torgate >/dev/null 2>&1; then useradd --system --no-create-home --home-dir /var/lib/tor-gate --shell /usr/sbin/nologin --groups debian-tor torgate; fi
chown torgate:torgate /var/lib/tor-gate
chown root:torgate /etc/tor-gate
chmod 750 /etc/tor-gate
install -o root -g root -m 700 "$BASE/scripts/tor-gate-peer" /usr/local/sbin/tor-gate-peer
cat > /etc/sudoers.d/tor-gate <<'SUDO'
torgate ALL=(root) NOPASSWD: /usr/local/sbin/tor-gate-peer *
SUDO
chmod 440 /etc/sudoers.d/tor-gate
visudo -cf /etc/sudoers.d/tor-gate >/dev/null
install -o root -g root -m 755 "$BASE/torgate-linux-arm64" /usr/local/bin/tor-gate
if [[ -n "${TG_PASSWORD:-}" ]]; then
  pass="$TG_PASSWORD"
elif [[ -f /etc/tor-gate/password.hash ]]; then
  echo 'Mantendo senha administrativa existente em /etc/tor-gate/password.hash'
  pass=""
else
  printf 'Defina a senha administrativa (mínimo 12 caracteres; não aparece no terminal): '
  read -r -s pass; echo
fi

if [[ -n "$pass" ]]; then
  [[ ${#pass} -ge 12 ]] || { echo 'Senha muito curta (mínimo 12 caracteres)'; exit 1; }
  printf '%s' "$pass" | /usr/local/bin/tor-gate hash-password > /etc/tor-gate/password.hash
  unset pass
  chown root:torgate /etc/tor-gate/password.hash
  chmod 640 /etc/tor-gate/password.hash
fi
# Admin VPN only reaches the dashboard at 10.88.0.1:8443; no forwarding.
serverkey="$(wg genkey)"; serverpub="$(printf '%s\n' "$serverkey" | wg pubkey)"
clientkey="$(wg genkey)"; clientpub="$(printf '%s\n' "$clientkey" | wg pubkey)"
cat > /etc/wireguard/wg-admin.conf <<CFG
[Interface]
Address = 10.88.0.1/24
ListenPort = 51821
PrivateKey = $serverkey
SaveConfig = false

[Peer]
PublicKey = $clientpub
AllowedIPs = 10.88.0.2/32
CFG
chmod 600 /etc/wireguard/wg-admin.conf
endpoint="$(sed -n 's/^ENDPOINT=//p' /etc/torwg/config.env | head -1 | tr -d '\r\"')"
[[ "$endpoint" =~ ^[A-Za-z0-9.-]+$ ]] || { echo 'ENDPOINT inválido em /etc/torwg/config.env' >&2; exit 1; }
cat > /etc/tor-gate/admin-mobile.conf <<CFG
[Interface]
PrivateKey = $clientkey
Address = 10.88.0.2/32
MTU = 1280

[Peer]
PublicKey = $serverpub
Endpoint = ${endpoint}:51821
AllowedIPs = 10.88.0.1/32
PersistentKeepalive = 25
CFG
chmod 600 /etc/tor-gate/admin-mobile.conf
# Generate TLS certificate with IP SAN; client must trust it explicitly for clean browser UX.
openssl req -x509 -newkey rsa:2048 -sha256 -nodes -days 365 -subj '/CN=10.88.0.1' \
  -addext 'subjectAltName=IP:10.88.0.1' \
  -keyout /etc/tor-gate/tls.key -out /etc/tor-gate/tls.crt >/dev/null 2>&1
chmod 640 /etc/tor-gate/tls.key
chown root:torgate /etc/tor-gate/tls.key
chmod 644 /etc/tor-gate/tls.crt
# Tor ControlPort on loopback, group-readable cookie. Keep existing gateway torrc intact.
if ! grep -Eq '^[[:space:]]*ControlPort[[:space:]]+127\.0\.0\.1:9051' /etc/tor/torrc; then
  cat >> /etc/tor/torrc <<'TOR'

# TorGate read-only controller (commands restricted in TorGate code)
ControlPort 127.0.0.1:9051
CookieAuthentication 1
CookieAuthFileGroupReadable 1
TOR
fi
tor --verify-config -f /etc/tor/torrc >/dev/null
cat > /etc/systemd/system/tor-gate.service <<'UNIT'
[Unit]
Description=TorGate - telemetria WireGuard e Tor
After=network-online.target tor@default.service wg-quick@wg-admin.service
Wants=network-online.target
StartLimitIntervalSec=120
StartLimitBurst=4

[Service]
Type=simple
User=torgate
Group=torgate
SupplementaryGroups=debian-tor
WorkingDirectory=/var/lib/tor-gate
Environment=TG_LISTEN=10.88.0.1:8443
Environment=TG_CERT=/etc/tor-gate/tls.crt
Environment=TG_KEY=/etc/tor-gate/tls.key
Environment=TG_DATA_DIR=/var/lib/tor-gate
Environment=TG_PASSWORD_FILE=/etc/tor-gate/password.hash
Environment=TG_TOR_COOKIE=/run/tor/control.authcookie
ExecStart=/usr/local/bin/tor-gate
Restart=on-failure
RestartSec=10
NoNewPrivileges=false
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/tor-gate /etc/wireguard /etc/tor-gate /run/lock
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectControlGroups=true
RestrictSUIDSGID=false
LockPersonality=true
UMask=0077

[Install]
WantedBy=multi-user.target
UNIT
# CLI nft with braces in systemd ExecStart is fragile; use static nft file instead.
cat > /etc/tor-gate/admin-filter.nft <<'NFT'
table inet torgate_admin {
 chain input {
  type filter hook input priority -20; policy accept;
  iifname "wg-admin" ip daddr 10.88.0.1 tcp dport 8443 accept
  iifname "wg-admin" drop
 }
 chain forward {
  type filter hook forward priority -20; policy accept;
  iifname "wg-admin" drop
  oifname "wg-admin" drop
 }
}
NFT
cat > /usr/local/sbin/tor-gate-admin-filter <<'FILTER'
#!/bin/sh
set -eu
/usr/sbin/nft -c -f /etc/tor-gate/admin-filter.nft
/usr/sbin/nft list table inet torgate_admin >/dev/null 2>&1 && exit 0
exec /usr/sbin/nft -f /etc/tor-gate/admin-filter.nft
FILTER
chmod 700 /usr/local/sbin/tor-gate-admin-filter
cat > /etc/systemd/system/tor-gate-admin-filter.service <<'UNIT'
[Unit]
Description=TorGate administrative VPN firewall
Before=wg-quick@wg-admin.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/sbin/tor-gate-admin-filter
ExecStop=/bin/true

[Install]
WantedBy=multi-user.target
UNIT
mkdir -p /etc/systemd/system/wg-quick@wg-admin.service.d
cat > /etc/systemd/system/wg-quick@wg-admin.service.d/filter.conf <<'UNIT'
[Unit]
Requires=tor-gate-admin-filter.service
After=tor-gate-admin-filter.service
UNIT
/usr/sbin/nft -c -f /etc/tor-gate/admin-filter.nft
systemctl daemon-reload
systemctl enable --now tor-gate-admin-filter wg-quick@wg-admin
systemctl restart tor@default
systemctl enable --now tor-gate
printf '\nInstalação concluída.\n- Encaminhe também UDP 51821 no roteador para este Pi.\n- No terminal local/SSH protegido, gere QR ADMIN: sudo qrencode -t ansiutf8 < /etc/tor-gate/admin-mobile.conf\n- Após conectar wg-admin, abra https://10.88.0.1:8443\n- Certificado autoassinado: confie nele somente após validar a impressão digital local.\n- Backup: %s\n' "$backup"
