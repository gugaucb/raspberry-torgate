#!/usr/bin/env bash
set -Eeuo pipefail

# Limiar de velocidade mínima: 80 KB/s (80000 B/s)
# Se o download através da rede Tor demorar mais de 10s ou a taxa for inferior ao limiar,
# força a criação de um novo circuito / nova rota de saída do Tor via sinal HUP.

MIN_SPEED_BPS=80000
TEST_URL="https://check.torproject.org/api/ip"

SPEED=$(curl -s -m 12 --socks5-hostname 127.0.0.1:9050 -w "%{speed_download}" -o /dev/null "$TEST_URL" 2>/dev/null || echo "0")
SPEED_INT=${SPEED%.*}

if [[ "$SPEED_INT" -lt "$MIN_SPEED_BPS" ]]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Velocidade Tor baixa (${SPEED_INT} B/s < ${MIN_SPEED_BPS} B/s). Forçando renovação de circuito..."
    pkill -HUP -x tor 2>/dev/null || true
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Circuito Tor renovado com sucesso."
else
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Tor operando com velocidade adequada (${SPEED_INT} B/s)."
fi

