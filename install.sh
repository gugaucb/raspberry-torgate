#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo 'Execute: sudo bash install.sh IP_PUBLICO_OU_DDNS'; exit 1; }
ENDPOINT="${1:-}"
[[ "$ENDPOINT" =~ ^[a-zA-Z0-9.-]+$ ]] || { echo 'Informe IPv4 publico ou nome DDNS como argumento (sem porta).'; exit 1; }
[[ $(uname -m) == aarch64 || $(uname -m) == armv7l ]] || { echo 'AVISO: arquitetura nao e Raspberry Pi ARM'; }
[[ -e /etc/os-release ]] && . /etc/os-release
if [[ ${ID:-} != raspbian && ${ID:-} != debian ]]; then echo 'Requer Raspberry Pi OS ou Debian'; exit 1; fi
if [[ -e /etc/wireguard/wg0.conf || -e /etc/torwg/config.env ]]; then echo 'Instalacao existente detectada; abortando para evitar sobrescrita.'; exit 1; fi
if [[ $(sysctl -n net.ipv4.ip_forward) != 0 || $(sysctl -n net.ipv6.conf.all.forwarding) != 0 ]]; then echo 'AVISO: forwarding existente habilitado. Configure este Pi como gateway dedicado antes de prosseguir.'; exit 1; fi
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y wireguard-tools tor nftables qrencode curl ca-certificates iproute2
install -d -m 700 /etc/torwg /etc/wireguard /etc/tor/torrc.d
wg genkey > /etc/torwg/server.key
wg pubkey < /etc/torwg/server.key > /etc/torwg/server.pub
wg genkey > /etc/torwg/mobile.key
wg pubkey < /etc/torwg/mobile.key > /etc/torwg/mobile.pub
printf 'ENDPOINT=%s\n' "$ENDPOINT" > /etc/torwg/config.env
cat > /etc/wireguard/wg0.conf <<CFG
[Interface]
Address = 10.77.0.1/24, fd42:77:0:0::1/64
ListenPort = 51820
PrivateKey = $(cat /etc/torwg/server.key)
SaveConfig = false

[Peer]
PublicKey = $(cat /etc/torwg/mobile.pub)
AllowedIPs = 10.77.0.2/32, fd42:77:0:0::2/128
CFG
chmod 600 /etc/wireguard/wg0.conf
cat > /etc/torwg/mobile.conf <<CFG
[Interface]
PrivateKey = $(cat /etc/torwg/mobile.key)
Address = 10.77.0.2/32, fd42:77:0:0::2/128
DNS = 10.77.0.1
MTU = 1280

[Peer]
PublicKey = $(cat /etc/torwg/server.pub)
Endpoint = ${ENDPOINT}:51820
AllowedIPs = 0.0.0.0/0, ::/0
PersistentKeepalive = 25
CFG
chmod 600 /etc/torwg/mobile.conf
cat > /etc/torwg/torrc.gateway <<'CFG'
ClientOnly 1
SocksPort 127.0.0.1:9050
TransPort 10.77.0.1:9040
DNSPort 10.77.0.1:5353
AutomapHostsOnResolve 1
VirtualAddrNetworkIPv4 10.192.0.0/10
CFG
if [[ -f /etc/tor/torrc ]]; then cp -a /etc/tor/torrc "/etc/torwg/torrc.backup.$(date +%Y%m%d%H%M%S)"; fi
cp /etc/torwg/torrc.gateway /etc/tor/torrc
chmod 644 /etc/tor/torrc
cat > /etc/torwg/firewall.nft <<'NFT'
table inet torwg {
  chain guard {
    type filter hook prerouting priority -150; policy accept;
    iifname "wg0" meta nfproto ipv6 drop
    iifname "wg0" meta l4proto udp udp dport != 53 drop
    iifname "wg0" meta l4proto tcp tcp dport 53 drop
    iifname "wg0" meta l4proto != { tcp, udp } drop
  }
  chain vpn_nat {
    type nat hook prerouting priority dstnat; policy accept;
    iifname "wg0" meta nfproto ipv4 udp dport 53 redirect to :5353
    iifname "wg0" meta nfproto ipv4 meta l4proto tcp redirect to :9040
  }
  chain vpn_input {
    type filter hook input priority -10; policy accept;
    iifname "wg0" ip protocol tcp tcp dport 9040 accept
    iifname "wg0" ip protocol udp udp dport 5353 accept
    iifname "wg0" drop
  }
  chain vpn_forward {
    type filter hook forward priority -10; policy accept;
    iifname "wg0" drop
    oifname "wg0" drop
  }
}
NFT
cat > /usr/local/sbin/torwg-firewall <<'SH'
#!/usr/bin/env bash
set -Eeuo pipefail
case "${1:-}" in
  start)
    /usr/sbin/nft -c -f /etc/torwg/firewall.nft
    if /usr/sbin/nft list table inet torwg >/dev/null 2>&1; then
      /usr/sbin/nft delete table inet torwg
    fi
    /usr/sbin/nft -f /etc/torwg/firewall.nft
    ;;
  stop)
    # Fail-closed: nao remova o firewall enquanto o tunel estiver ativo.
    if ip link show wg0 >/dev/null 2>&1; then
      echo 'wg0 ainda ativo: nao remover firewall' >&2
      exit 1
    fi
    /usr/sbin/nft delete table inet torwg 2>/dev/null || true
    ;;
  *) echo 'Uso: torwg-firewall start|stop'; exit 2;;
esac
SH
chmod 700 /usr/local/sbin/torwg-firewall
cat > /etc/systemd/system/torwg-firewall.service <<'UNIT'
[Unit]
Description=Tor WireGuard VPN traffic guard
After=network-pre.target
Before=wg-quick@wg0.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/sbin/torwg-firewall start
ExecStop=/usr/local/sbin/torwg-firewall stop

[Install]
WantedBy=multi-user.target
UNIT
mkdir -p /etc/systemd/system/wg-quick@wg0.service.d /etc/systemd/system/tor@default.service.d
cat > /etc/systemd/system/wg-quick@wg0.service.d/torwg.conf <<'UNIT'
[Unit]
Requires=torwg-firewall.service
After=torwg-firewall.service
UNIT
cat > /etc/systemd/system/tor@default.service.d/torwg.conf <<'UNIT'
[Unit]
Requires=wg-quick@wg0.service
After=wg-quick@wg0.service
UNIT
cat > /etc/sysctl.d/90-torwg.conf <<'SYS'
net.ipv4.ip_forward = 0
net.ipv6.conf.all.forwarding = 0
SYS
sysctl --system >/dev/null
/usr/sbin/nft -c -f /etc/torwg/firewall.nft
tor --verify-config -f /etc/tor/torrc >/dev/null
systemctl daemon-reload
# O tor default sera iniciado so depois que wg0 estiver pronto.
systemctl stop tor@default.service 2>/dev/null || true
systemctl enable --now torwg-firewall.service
systemctl enable --now wg-quick@wg0.service
systemctl enable --now tor@default.service
printf '\nInstalacao concluida. Perfil movel: /etc/torwg/mobile.conf\n'
echo 'Para exibir QR code no terminal: sudo qrencode -t ansiutf8 < /etc/torwg/mobile.conf'
echo 'Para verificar: sudo bash test.sh (na pasta do pacote)'
