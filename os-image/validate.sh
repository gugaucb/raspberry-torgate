#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
OS_DIR="${ROOT_DIR}/os-image"
STAGE_DIR="${OS_DIR}/stage-torgate"

echo "==> 1. Verificando estrutura do estágio pi-gen..."
for req in \
  "${OS_DIR}/config" \
  "${STAGE_DIR}/EXPORT_IMAGE" \
  "${STAGE_DIR}/prerun.sh" \
  "${STAGE_DIR}/00-packages/00-packages" \
  "${STAGE_DIR}/01-torgate-system/00-run.sh" \
  "${STAGE_DIR}/01-torgate-system/01-run-chroot.sh" \
  "${STAGE_DIR}/02-hardening/00-run-chroot.sh"
do
  [[ -e "$req" ]] || { echo "ERRO: arquivo obrigatório ausente: $req" >&2; exit 1; }
done

if grep -qx 'dnsmasq' "${STAGE_DIR}/00-packages/00-packages"; then
  echo "ERRO: use 'dnsmasq-base' em vez de 'dnsmasq' para evitar conflito com DNSPort 53." >&2
  exit 1
fi
grep -qx 'dnsmasq-base' "${STAGE_DIR}/00-packages/00-packages" || {
  echo "ERRO: 'dnsmasq-base' não encontrado em 00-packages." >&2
  exit 1
}

echo "==> 2. Verificando permissões executáveis..."
for exec_file in \
  "${OS_DIR}/build.sh" \
  "${OS_DIR}/validate.sh" \
  "${STAGE_DIR}/prerun.sh" \
  "${STAGE_DIR}/01-torgate-system/00-run.sh" \
  "${STAGE_DIR}/01-torgate-system/01-run-chroot.sh" \
  "${STAGE_DIR}/02-hardening/00-run-chroot.sh" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/"*
do
  [[ -x "$exec_file" ]] || { echo "ERRO: falta permissão de execução em $exec_file" >&2; exit 1; }
done

echo "==> 3. Validando sintaxe Bash (bash -n) e Python (py_compile)..."
for sh_file in \
  "${OS_DIR}/build.sh" \
  "${OS_DIR}/validate.sh" \
  "${STAGE_DIR}/prerun.sh" \
  "${STAGE_DIR}/01-torgate-system/00-run.sh" \
  "${STAGE_DIR}/01-torgate-system/01-run-chroot.sh" \
  "${STAGE_DIR}/02-hardening/00-run-chroot.sh" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torwg-firewall" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/tor-gate-admin-filter" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/tor-circuit-watchdog" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torwg-duckdns-update" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-hotspot" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-firstboot" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-finalize" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-healthcheck" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-update" \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-factory-reset"
do
  bash -n "$sh_file"
done

python3 -m py_compile \
  "${STAGE_DIR}/01-torgate-system/files/usr/local/sbin/torgate-apply-config" \
  "${ROOT_DIR}/torgate/scripts/tor-gate-peer"

echo "==> 4. Auditando os-image/ contra segredos ou IPs hardcoded..."
if grep -rnE '192\.168\.15\.|BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY|pbkdf2-250k:' "${OS_DIR}/stage-torgate" "${OS_DIR}/config"; then
  echo "ERRO: possível segredo ou IP LAN hardcoded encontrado em os-image!" >&2
  exit 1
fi

echo "==> 5. Executando testes Go (torgate + setup-wizard)..."
(cd "${ROOT_DIR}/torgate" && go test ./...)
(cd "${OS_DIR}/setup-wizard" && go test ./...)

echo "==> 6. Testando cross-compilation estática ARM64..."
TMP_BIN_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_BIN_DIR"' EXIT
(cd "${ROOT_DIR}/torgate" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${TMP_BIN_DIR}/tor-gate" .)
(cd "${OS_DIR}/setup-wizard" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${TMP_BIN_DIR}/torgate-setup-web" .)

for bin in "${TMP_BIN_DIR}/tor-gate" "${TMP_BIN_DIR}/torgate-setup-web"; do
  file "$bin" | grep -qE 'ELF 64-bit.*ARM aarch64' || {
    echo "ERRO: $bin não é ELF 64-bit ARM aarch64." >&2
    exit 1
  }
done

echo "==> 7. Executando testes unitários do provisionador (torgate-apply-config)..."
python3 -m unittest "${OS_DIR}/tests/test_apply_config.py"

echo "==> Validação concluída com sucesso."
