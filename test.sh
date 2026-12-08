#!/usr/bin/env bash
set -u
pass(){ printf '[OK] %s\n' "$1"; }
fail(){ printf '[FALHOU] %s\n' "$1"; }
[[ $EUID -eq 0 ]] || { echo 'Execute com sudo'; exit 1; }

for name in torwg-firewall wg-quick@wg0 tor@default torwg-duckdns.timer tor-circuit-watchdog.timer; do
 if systemctl is-active --quiet "$name"; then pass "servico $name"; else fail "servico $name"; fi
done

if nft list table inet torwg >/dev/null 2>&1; then pass 'tabela nftables torwg'; else fail 'tabela nftables torwg'; fi
if [[ $(sysctl -n net.ipv4.ip_forward) == 0 && $(sysctl -n net.ipv6.conf.all.forwarding) == 0 ]]; then pass 'encaminhamento IP desativado (fail-closed)'; else fail 'encaminhamento IP ativado'; fi

ss -lntu | grep -E '(:9040|:5353|:51900|:9050|:9051)' || true
wg show wg0

printf '\nDiagnóstico completo: /usr/local/sbin/torwg-healthcheck\n'
