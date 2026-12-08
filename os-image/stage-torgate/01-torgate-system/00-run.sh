#!/bin/bash -e

install -d -m 755 "${ROOTFS_DIR}/etc/sysctl.d" \
  "${ROOTFS_DIR}/etc/systemd/journald.conf.d" \
  "${ROOTFS_DIR}/etc/sudoers.d" \
  "${ROOTFS_DIR}/etc/tor" \
  "${ROOTFS_DIR}/etc/avahi/services" \
  "${ROOTFS_DIR}/etc/systemd/system/wg-quick@wg0.service.d" \
  "${ROOTFS_DIR}/etc/systemd/system/tor@default.service.d" \
  "${ROOTFS_DIR}/etc/systemd/system/wg-quick@wg-admin.service.d" \
  "${ROOTFS_DIR}/usr/local/bin" \
  "${ROOTFS_DIR}/usr/local/sbin"

install -d -m 700 "${ROOTFS_DIR}/etc/torwg" \
  "${ROOTFS_DIR}/etc/tor-gate" \
  "${ROOTFS_DIR}/etc/wireguard" \
  "${ROOTFS_DIR}/var/lib/tor-gate" \
  "${ROOTFS_DIR}/var/backups/tor-gate"

install -m 644 files/etc/sysctl.d/90-torwg.conf "${ROOTFS_DIR}/etc/sysctl.d/90-torwg.conf"
install -m 644 files/etc/systemd/journald.conf.d/torgate.conf "${ROOTFS_DIR}/etc/systemd/journald.conf.d/torgate.conf"
install -m 440 files/etc/sudoers.d/tor-gate "${ROOTFS_DIR}/etc/sudoers.d/tor-gate"
install -m 644 files/etc/tor/torrc "${ROOTFS_DIR}/etc/tor/torrc"
install -m 644 files/etc/torwg/firewall.nft "${ROOTFS_DIR}/etc/torwg/firewall.nft"
install -m 644 files/etc/tor-gate/admin-filter.nft "${ROOTFS_DIR}/etc/tor-gate/admin-filter.nft"
install -m 644 files/etc/avahi/services/torgate-setup.service "${ROOTFS_DIR}/etc/avahi/services/torgate-setup.service"

for unit in \
  torwg-firewall.service \
  tor-gate-admin-filter.service \
  tor-gate.service \
  tor-circuit-watchdog.service \
  tor-circuit-watchdog.timer \
  torwg-duckdns.service \
  torwg-duckdns.timer \
  torgate-firstboot.service \
  torgate-setup-web.service
do
  install -m 644 "files/etc/systemd/system/${unit}" "${ROOTFS_DIR}/etc/systemd/system/${unit}"
done

install -m 644 files/etc/systemd/system/wg-quick@wg0.service.d/torwg.conf "${ROOTFS_DIR}/etc/systemd/system/wg-quick@wg0.service.d/torwg.conf"
install -m 644 files/etc/systemd/system/tor@default.service.d/torwg.conf "${ROOTFS_DIR}/etc/systemd/system/tor@default.service.d/torwg.conf"
install -m 644 files/etc/systemd/system/wg-quick@wg-admin.service.d/filter.conf "${ROOTFS_DIR}/etc/systemd/system/wg-quick@wg-admin.service.d/filter.conf"

for sbin_file in files/usr/local/sbin/*; do
  [ -f "$sbin_file" ] || continue
  name="$(basename "$sbin_file")"
  install -m 700 "$sbin_file" "${ROOTFS_DIR}/usr/local/sbin/${name}"
done

BIN_DIR="${TORGATE_BIN_DIR:-files/usr/local/bin}"
for bin_name in tor-gate torgate-setup-web; do
  if [ ! -f "${BIN_DIR}/${bin_name}" ]; then
    echo "ERRO: binário ${BIN_DIR}/${bin_name} ausente!" >&2
    exit 1
  fi
  install -m 755 "${BIN_DIR}/${bin_name}" "${ROOTFS_DIR}/usr/local/bin/${bin_name}"
done

if [ ! -f "${ROOTFS_DIR}/usr/local/sbin/tor-gate-peer" ]; then
  echo "ERRO: helper /usr/local/sbin/tor-gate-peer ausente!" >&2
  exit 1
fi
chmod 700 "${ROOTFS_DIR}/usr/local/sbin/tor-gate-peer"
