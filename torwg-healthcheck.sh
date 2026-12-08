#!/usr/bin/env bash
set -u
echo "=========================================================="
echo "           TOR WIREGUARD GATEWAY HEALTHCHECK              "
echo "=========================================================="
echo "--- Estado dos Serviços ---"
for s in torwg-firewall wg-quick@wg0 tor@default torwg-duckdns.timer tor-circuit-watchdog.timer; do
    printf "%-30s: %s\n" "$s" "$(systemctl is-active "$s" 2>/dev/null || echo 'INATIVO')"
done

echo ""
echo "--- WireGuard Status (wg show wg0) ---"
wg show wg0 2>/dev/null || echo "Interface wg0 não ativa"

echo ""
echo "--- Firewall Tor Ruleset (nftables) ---"
if nft list table inet torwg >/dev/null 2>&1; then
    echo "Tabela 'inet torwg' está CARREGADA e ATIVA"
else
    echo "ERRO: Tabela 'inet torwg' NÃO encontrada!"
fi

echo ""
echo "--- Fail-Closed Status ---"
V4_FW=$(sysctl -n net.ipv4.ip_forward)
V6_FW=$(sysctl -n net.ipv6.conf.all.forwarding)
echo "IPv4 Forwarding: $V4_FW (0 = Bloqueado/Correto)"
echo "IPv6 Forwarding: $V6_FW (0 = Bloqueado/Correto)"

echo ""
echo "--- DuckDNS Última Atualização ---"
systemctl status torwg-duckdns.service --no-pager -n 5 2>/dev/null || true

echo ""
echo "--- Temperatura e Recursos ---"
if [[ -f /sys/class/thermal/thermal_zone0/temp ]]; then
    awk '{print "Temperatura CPU: " $1/1000 " °C"}' /sys/class/thermal/thermal_zone0/temp
fi
free -h | grep -E 'Mem|Swap'
df -h / | tail -n 1 | awk '{print "Espaço Livre em /: " $4 " (" $5 " usado)"}'

echo ""
echo "--- Teste de Saída Tor (via Socks local) ---"
IP_TOR=$(curl -s -m 10 --socks5-hostname 127.0.0.1:9050 https://check.torproject.org/api/ip 2>/dev/null || echo "FALHA")
echo "IP Tor Retornado: $IP_TOR"
echo "=========================================================="

