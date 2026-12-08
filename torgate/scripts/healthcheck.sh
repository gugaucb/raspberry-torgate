#!/usr/bin/env bash
set -u
printf '\nTorGate — diagnóstico local (%s)\n\n' "$(date -Is)"
for u in tor-gate wg-quick@wg0 wg-quick@wg-admin tor@default torwg-duckdns.timer tor-gate-admin-filter; do
  printf '%-32s %s\n' "$u" "$(systemctl is-active "$u" 2>/dev/null || true)"
done
printf '\nInterfaces:\n'
ip -brief address show wg0 2>/dev/null || true
ip -brief address show wg-admin 2>/dev/null || true
printf '\nPeers (chaves públicas):\n'
sudo wg show wg0 peers 2>/dev/null || true
printf '\nStatus ControlPort:\n'
ss -ltn '( sport = :9051 )' 2>/dev/null || true
printf '\nRecursos:\n'
free -h | head -2
df -h / | tail -1
if [[ -r /sys/class/thermal/thermal_zone0/temp ]]; then awk '{printf "Temperatura: %.1f°C\n", $1/1000}' /sys/class/thermal/thermal_zone0/temp; fi
printf '\nÚltimos eventos do serviço (sem segredos esperados):\n'
journalctl -u tor-gate -n 10 --no-pager --output=short-iso 2>/dev/null || true
