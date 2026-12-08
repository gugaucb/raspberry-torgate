# TorGate OS — Imagem Customizada para Raspberry Pi (ARM64)

Esta pasta contém tudo o que é necessário para construir uma imagem oficial e reproduzível do **TorGate OS** (`.img.xz`) baseada no **Raspberry Pi OS Lite 64-bit (Debian Bookworm)** via **`pi-gen`**.

## Hardware Compatível

Imagem única ARM64 (`aarch64`) compatível com:
- **Raspberry Pi Zero 2 W** (512 MB RAM — alvo principal com otimizações de memória e swap)
- **Raspberry Pi 3 B / 3 B+**
- **Raspberry Pi 4 Model B**
- **Raspberry Pi 5**

## Arquitetura de Primeiro Boot (Zero Segredos Pré-Gravados)

A imagem `.img.xz` distribuída **não contém** chaves WireGuard, certificados TLS, senhas administrativas ou tokens DuckDNS pré-gravados. Tudo é gerado localmente e de forma única no primeiro boot do dispositivo:

1. **Detecção de Rede (`torgate-firstboot`):**
   - Aguarda até 25 segundos por um IPv4 global na LAN (cabo Ethernet ou Wi-Fi pré-configurado no Raspberry Pi Imager).
   - **Se houver LAN:** anuncia `http://torgate.local` via mDNS (`avahi-daemon`) e sobe o assistente web na porta `80`.
   - **Se não houver LAN:** escaneia as redes Wi-Fi disponíveis antes de assumir a interface, sobe um hotspot WPA2 temporário **`TorGate-Setup-XXXX`** (senha: `torgate-setup`, IP `10.99.0.1`) com portal cativo (`dnsmasq-base` + `hostapd`) e abre o assistente web em `http://10.99.0.1`.
2. **Assistente Web (`torgate-setup-web`):**
   - Coleta Wi-Fi doméstico (quando em modo hotspot), DuckDNS ou IP/DDNS próprio, portas UDP WireGuard (`51900` e `51821` por padrão) e a senha administrativa (mínimo 12 caracteres).
3. **Provisionamento Atômico (`torgate-apply-config`):**
   - Gera chaves WireGuard exclusivas para `wg0` e `wg-admin`, certificado TLS autoassinado (`SAN=IP:10.88.0.1`), hash PBKDF2-HMAC-SHA256 da senha e exibe ambos os **QR Codes** + arquivos `.conf` para download + fingerprint SHA-256 TLS.
4. **Ativação Definitiva (`torgate-finalize`):**
   - Ao clicar em **Concluir e Ativar TorGate** (ou automaticamente após 15 minutos), desativa permanentemente o hotspot e o assistente de setup, conecta no Wi-Fi configurado e inicia os serviços de produção na ordem *fail-closed* (`torwg-firewall` → `wg-quick@wg0` → `tor@default` → `tor-gate-admin-filter` → `wg-quick@wg-admin` → `tor-gate`).

## Estrutura de Arquivos

```text
os-image/
├── config                  # Configuração pi-gen (arm64 Bookworm Lite)
├── build.sh                # Driver local de compilação e geração via Docker
├── validate.sh             # Suite offline de validação (lint, testes Go, cross-compile, Python)
├── setup-wizard/           # Aplicação Go + frontend web do assistente de 1º boot
├── stage-torgate/          # Estágio customizado do pi-gen (pacotes, systemd, nftables, hardening)
└── tests/                  # Testes unitários do motor de provisionamento (torgate-apply-config)
```

## Validação Rápida (Offline)

Execute antes de gerar uma imagem ou enviar código:

```bash
bash os-image/validate.sh
```

Para compilar apenas os binários ARM64 estáticos sem rodar o build completo do sistema operacional:

```bash
bash os-image/build.sh --prepare-only
```

## Como Gerar a Imagem `.img.xz`

### Opção A: Localmente via Docker (macOS / Linux)

Pré-requisitos: `go` (1.23+), `git` e `docker` em execução (com emulação QEMU ARM64 habilitada no Docker Desktop).

```bash
bash os-image/build.sh --version 0.1.1
```

Ao final, a imagem e o checksum estarão em:
- `os-image/deploy/torgate-os-v0.1.1-arm64.img.xz`
- `os-image/deploy/torgate-os-v0.1.1-arm64.img.xz.sha256`

### Opção B: GitHub Actions (CI/CD)

O workflow [`.github/workflows/build-os-image.yml`](../.github/workflows/build-os-image.yml) valida e compila automaticamente a imagem ARM64 ao publicar uma tag `v*` (ou via execução manual `workflow_dispatch`).

## Gravação no Cartão microSD

1. Abra o **Raspberry Pi Imager**.
2. Em **Sistema Operacional**, selecione **Usar imagem personalizada** e escolha o arquivo `torgate-os-v*-arm64.img.xz`.
3. Selecione seu cartão microSD.
4. *(Opcional)* Nas configurações avançadas do Imager, você pode pré-configurar sua rede Wi-Fi caso queira que o TorGate suba direto em modo LAN (`http://torgate.local`). Caso contrário, use o hotspot **`TorGate-Setup-XXXX`**.
5. Grave no cartão, insira no Raspberry Pi e ligue.

## Ferramentas Operacionais no Sistema Instalado

- `sudo torgate-healthcheck` — Diagnóstico completo de serviços, firewall `nftables`, *fail-closed* e saída Tor.
- `sudo torgate-update --binary /caminho/tor-gate --sha256 <HEX>` — Atualização segura do binário `tor-gate` com verificação SHA-256, checagem ARM64 e rollback automático.
- `sudo torgate-factory-reset` — Zera chaves, senhas e métricas, retornando o dispositivo ao assistente de primeiro boot.
