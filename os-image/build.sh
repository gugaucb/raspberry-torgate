#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
OS_DIR="${ROOT_DIR}/os-image"
STAGING_BIN="${OS_DIR}/staging/bin"
WORK_DIR="${OS_DIR}/work"
DEPLOY_DIR="${OS_DIR}/deploy"

PREPARE_ONLY=0
CLEAN=0
SKIP_VALIDATE=0
PIGEN_REF="bookworm-arm64"
VERSION="0.1.1"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prepare-only) PREPARE_ONLY=1; shift ;;
    --clean) CLEAN=1; shift ;;
    --skip-validate) SKIP_VALIDATE=1; shift ;;
    --pigen-ref) PIGEN_REF="${2:-}"; shift 2 ;;
    --version) VERSION="${2:-}"; shift 2 ;;
    -h|--help)
      cat <<'HELP'
Uso: bash os-image/build.sh [opções]
  --prepare-only      Compila binários ARM64 e prepara staging sem rodar Docker pi-gen
  --clean             Limpa work/ e staging/ antes de iniciar
  --skip-validate     Pula os-image/validate.sh
  --pigen-ref REF     Branch/tag do RPi-Distro/pi-gen (padrão: bookworm-arm64)
  --version VER       Versão da imagem gerada (padrão: 0.1.1)
HELP
      exit 0
      ;;
    *) echo "Opção desconhecida: $1" >&2; exit 2 ;;
  esac
done

if [[ "$CLEAN" -eq 1 ]]; then
  rm -rf "$WORK_DIR" "$STAGING_BIN"
fi

if [[ "$SKIP_VALIDATE" -eq 0 ]]; then
  bash "${OS_DIR}/validate.sh"
fi

command -v go >/dev/null || { echo "Erro: Go não encontrado no PATH." >&2; exit 1; }

echo "==> Compilando binários estáticos ARM64 em ${STAGING_BIN}..."
mkdir -p "$STAGING_BIN"
(cd "${ROOT_DIR}/torgate" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${STAGING_BIN}/tor-gate" .)
(cd "${OS_DIR}/setup-wizard" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${STAGING_BIN}/torgate-setup-web" .)
cp "${ROOT_DIR}/torgate/scripts/tor-gate-peer" "${STAGING_BIN}/tor-gate-peer"
chmod 755 "${STAGING_BIN}/tor-gate" "${STAGING_BIN}/torgate-setup-web"
chmod 700 "${STAGING_BIN}/tor-gate-peer"

if [[ "$PREPARE_ONLY" -eq 1 ]]; then
  echo "==> Modo --prepare-only concluído. Artefatos em: ${STAGING_BIN}"
  ls -lh "$STAGING_BIN"
  exit 0
fi

command -v git >/dev/null || { echo "Erro: git não encontrado." >&2; exit 1; }
command -v docker >/dev/null || { echo "Erro: docker não encontrado." >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "Erro: daemon Docker não está em execução." >&2; exit 1; }

PIGEN_DIR="${WORK_DIR}/pi-gen"
mkdir -p "$WORK_DIR" "$DEPLOY_DIR"

if [[ ! -d "${PIGEN_DIR}/.git" ]]; then
  echo "==> Clonando RPi-Distro/pi-gen (branch ${PIGEN_REF})..."
  git clone --depth 1 --branch "$PIGEN_REF" https://github.com/RPi-Distro/pi-gen.git "$PIGEN_DIR"
else
  echo "==> Atualizando pi-gen existente em ${PIGEN_DIR}..."
  git -C "$PIGEN_DIR" fetch --depth 1 origin "$PIGEN_REF"
  git -C "$PIGEN_DIR" checkout -f FETCH_HEAD
fi

echo "==> Preparando stage-torgate no workspace pi-gen..."
rm -rf "${PIGEN_DIR}/stage-torgate"
cp -a "${OS_DIR}/stage-torgate" "${PIGEN_DIR}/stage-torgate"
find "${PIGEN_DIR}/stage-torgate" -name '__pycache__' -type d -exec rm -rf {} +
cp "${OS_DIR}/config" "${PIGEN_DIR}/config"

mkdir -p "${PIGEN_DIR}/stage-torgate/01-torgate-system/files/usr/local/bin"
mkdir -p "${PIGEN_DIR}/stage-torgate/01-torgate-system/files/usr/local/sbin"
cp "${STAGING_BIN}/tor-gate" "${PIGEN_DIR}/stage-torgate/01-torgate-system/files/usr/local/bin/tor-gate"
cp "${STAGING_BIN}/torgate-setup-web" "${PIGEN_DIR}/stage-torgate/01-torgate-system/files/usr/local/bin/torgate-setup-web"
cp "${STAGING_BIN}/tor-gate-peer" "${PIGEN_DIR}/stage-torgate/01-torgate-system/files/usr/local/sbin/tor-gate-peer"

# Gera imagem apenas a partir de stage-torgate (não exportar stage2 nem estágios desktop)
touch "${PIGEN_DIR}/stage2/SKIP_IMAGES"
for st in stage3 stage4 stage5; do
  if [[ -d "${PIGEN_DIR}/${st}" ]]; then
    touch "${PIGEN_DIR}/${st}/SKIP" "${PIGEN_DIR}/${st}/SKIP_IMAGES"
  fi
done

echo "==> Executando pi-gen build-docker.sh..."
(cd "$PIGEN_DIR" && PIGEN_DOCKER_OPTS="--privileged" ./build-docker.sh)

OUT_IMG="$(find "${PIGEN_DIR}/deploy" -maxdepth 1 -type f -name '*.img.xz' | head -n 1)"
if [[ -z "$OUT_IMG" ]]; then
  echo "ERRO: nenhuma imagem .img.xz encontrada em ${PIGEN_DIR}/deploy" >&2
  exit 1
fi

FINAL_NAME="torgate-os-v${VERSION}-arm64.img.xz"
cp -f "$OUT_IMG" "${DEPLOY_DIR}/${FINAL_NAME}"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$DEPLOY_DIR" && sha256sum "$FINAL_NAME" > "${FINAL_NAME}.sha256")
else
  (cd "$DEPLOY_DIR" && shasum -a 256 "$FINAL_NAME" > "${FINAL_NAME}.sha256")
fi

echo "==> Imagem pronta em ${DEPLOY_DIR}/${FINAL_NAME}"
cat "${DEPLOY_DIR}/${FINAL_NAME}.sha256"
