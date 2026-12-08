#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo 'Execute: sudo bash configure-duckdns.sh'; exit 1; }
[[ -f /etc/torwg/mobile.conf && -f /etc/wireguard/wg0.conf ]] || { echo 'Instale primeiro WireGuard/Tor com install.sh'; exit 1; }
command -v curl >/dev/null || { echo 'curl nao encontrado. Rode sudo apt-get install curl'; exit 1; }
read -r -p 'Subdominio DuckDNS (ex.: meu-pi ou meu-pi.duckdns.org): ' DOMAIN
DOMAIN="${DOMAIN%.duckdns.org}"
DOMAIN="${DOMAIN,,}"
if [[ ! "$DOMAIN" =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]]; then echo 'Subdominio invalido'; exit 1; fi
read -r -s -p 'Token DuckDNS (entrada oculta): ' TOKEN
printf '\n'
if [[ ! "$TOKEN" =~ ^[a-zA-Z0-9-]{10,128}$ ]]; then echo 'Formato de token invalido'; exit 1; fi
install -d -m 700 /etc/torwg
printf 'DUCKDNS_DOMAIN=%s\nDUCKDNS_TOKEN=%s\n' "$DOMAIN" "$TOKEN" > /etc/torwg/duckdns.env
chmod 600 /etc/torwg/duckdns.env
unset TOKEN
cat > /usr/local/sbin/torwg-duckdns-update <<'UPD'
#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
source /etc/torwg/duckdns.env
[[ "$DUCKDNS_DOMAIN" =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || exit 1
[[ "$DUCKDNS_TOKEN" =~ ^[a-zA-Z0-9-]{10,128}$ ]] || exit 1
# Passa o URL ao curl pela entrada padrao (o token nao aparece na lista de processos).
RESPONSE="$(curl --silent --show-error --fail --proto '=https' --tlsv1.2 --connect-timeout 10 --max-time 25 --config - <<EOF
url = "https://www.duckdns.org/update?domains=${DUCKDNS_DOMAIN}&token=${DUCKDNS_TOKEN}&ip="
EOF
)" || { echo 'Falha de conexao ao atualizar DuckDNS' >&2; exit 1; }
if [[ "$RESPONSE" == OK ]]; then
    echo "DuckDNS atualizado: ${DUCKDNS_DOMAIN}.duckdns.org"
else
    echo 'DuckDNS retornou resposta de erro (KO ou inesperada)' >&2
    exit 1
fi
UPD
chmod 700 /usr/local/sbin/torwg-duckdns-update
cat > /etc/systemd/system/torwg-duckdns.service <<'UNIT'
[Unit]
Description=Atualizar endereco IPv4 no DuckDNS (WireGuard Tor)
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/torwg-duckdns-update
User=root
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ReadOnlyPaths=/etc/torwg/duckdns.env
UNIT
cat > /etc/systemd/system/torwg-duckdns.timer <<'UNIT'
[Unit]
Description=Atualizar DuckDNS a cada 5 minutos

[Timer]
OnBootSec=30s
OnUnitActiveSec=5min
RandomizedDelaySec=15s
Persistent=true
Unit=torwg-duckdns.service

[Install]
WantedBy=timers.target
UNIT
# Teste antes de alterar o perfil do celular.
systemctl daemon-reload
if ! systemctl start torwg-duckdns.service; then
    echo 'Falha na atualizacao: confira dominio e token (sudo journalctl -u torwg-duckdns -n 20).'
    exit 1
fi
systemctl enable --now torwg-duckdns.timer
cp -p /etc/torwg/mobile.conf "/etc/torwg/mobile.conf.before-duckdns.$(date +%Y%m%d%H%M%S)"
sed -i -E "s|^Endpoint[[:space:]]*=.*$|Endpoint = ${DOMAIN}.duckdns.org:51820|" /etc/torwg/mobile.conf
printf 'ENDPOINT=%s.duckdns.org\n' "$DOMAIN" > /etc/torwg/config.env
chmod 600 /etc/torwg/config.env /etc/torwg/mobile.conf
printf '\nDuckDNS configurado: %s.duckdns.org\n' "$DOMAIN"
echo 'Atualizacao: systemctl list-timers torwg-duckdns.timer'
echo 'Novo QR Code: sudo qrencode -t ansiutf8 < /etc/torwg/mobile.conf'
echo 'IMPORTANTE: atualize o perfil WireGuard ja importado no celular, caso o endpoint anterior fosse diferente.'
