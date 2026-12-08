#!/bin/bash -e

getent group debian-tor >/dev/null || { echo "Grupo debian-tor ausente." >&2; exit 1; }

if ! id torgate >/dev/null 2>&1; then
  useradd --system --no-create-home --home-dir /var/lib/tor-gate --shell /usr/sbin/nologin --groups debian-tor torgate
fi

chown root:root /etc/torwg /etc/wireguard /var/backups/tor-gate
chmod 700 /etc/torwg /etc/wireguard /var/backups/tor-gate

chown root:torgate /etc/tor-gate
chmod 750 /etc/tor-gate

chown torgate:torgate /var/lib/tor-gate
chmod 700 /var/lib/tor-gate

chown root:root /etc/sudoers.d/tor-gate
chmod 440 /etc/sudoers.d/tor-gate
visudo -cf /etc/sudoers.d/tor-gate

nft -c -f /etc/torwg/firewall.nft
nft -c -f /etc/tor-gate/admin-filter.nft
tor --verify-config -f /etc/tor/torrc

# Serviços que só devem rodar após provisionamento inicial (ou sob demanda no setup)
for svc in hostapd dnsmasq tor tor@default wg-quick@wg0 wg-quick@wg-admin tor-gate tor-circuit-watchdog.timer torwg-duckdns.timer torgate-setup-web; do
  systemctl disable "${svc}" 2>/dev/null || true
done

# Serviços de proteção e orquestrador de primeiro boot
systemctl enable torwg-firewall.service
systemctl enable tor-gate-admin-filter.service
systemctl enable torgate-firstboot.service
systemctl enable avahi-daemon.service
