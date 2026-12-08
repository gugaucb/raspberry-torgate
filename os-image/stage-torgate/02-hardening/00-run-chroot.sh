#!/bin/bash -e

# Garante que nenhum segredo pré-gerado foi incluído na imagem
for forbidden in \
  /etc/wireguard/wg0.conf \
  /etc/wireguard/wg-admin.conf \
  /etc/tor-gate/tls.key \
  /etc/tor-gate/tls.crt \
  /etc/tor-gate/password.hash \
  /etc/tor-gate/admin-mobile.conf \
  /etc/tor-gate/.provisioned \
  /etc/torwg/config.env \
  /etc/torwg/duckdns.env \
  /etc/torwg/mobile.conf
do
  if [ -e "${forbidden}" ]; then
    echo "ERRO DE SEGURANÇA: arquivo sensível encontrado na imagem: ${forbidden}" >&2
    exit 1
  fi
done

# Remove senha padrão caso exista usuário inicial sem credencial definida
if [ -n "${FIRST_USER_NAME:-}" ] && id "${FIRST_USER_NAME}" >/dev/null 2>&1; then
  passwd -l "${FIRST_USER_NAME}" 2>/dev/null || true
elif id pi >/dev/null 2>&1; then
  passwd -l pi 2>/dev/null || true
fi

# Configura swap conservador para estabilidade do Pi Zero 2 W (512 MB RAM)
if [ -f /etc/dphys-swapfile ]; then
  sed -i -E 's/^#?CONF_SWAPSIZE=.*/CONF_SWAPSIZE=256/' /etc/dphys-swapfile
fi

# Desabilita Bluetooth para economizar RAM no Pi Zero 2 W mantendo Wi-Fi ativo
systemctl disable bluetooth.service 2>/dev/null || true
systemctl disable hciuart.service 2>/dev/null || true

apt-get clean
rm -rf /var/cache/apt/archives/*.deb /tmp/* /var/tmp/*
