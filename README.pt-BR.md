[English](README.md) | [Português (BR)](README.pt-BR.md) | [Español](README.es.md) | [简体中文](README.zh-CN.md)

# Raspberry TorGate & TorGate OS

[![Licença: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Plataforma](https://img.shields.io/badge/Platform-Raspberry%20Pi%20ARM64-c51a4a.svg)](#compatibilidade-de-hardware)
[![Versão Go](https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg)](torgate/go.mod)
[![Build TorGate OS](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml)
[![CI](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml)

O **Raspberry TorGate** transforma um Raspberry Pi dedicado (incluindo o **Raspberry Pi Zero 2 W** de 512 MB de RAM) em um *appliance* gateway **WireGuard → Tor** com arquitetura *fail-closed*, VPN administrativa isolada (`wg-admin`), painel HTTPS leve em Go para telemetria e gestão de dispositivos, e uma imagem de sistema operacional customizada reproduzível (**TorGate OS**) sem nenhum segredo pré-gravado.

---

> [!WARNING]
> ## Aviso Legal e Isenção de Responsabilidade
>
> **LEIA ATENTAMENTE ANTES DE USAR, COMPILAR OU IMPLANTAR ESTE PROJETO:**
>
> 1. **Fornecido "NO ESTADO EM QUE SE ENCONTRA" (AS IS), sem garantias:** Este software, gerador de imagem, scripts e documentação são fornecidos **"NO ESTADO EM QUE SE ENCONTRAM"**, sem qualquer garantia expressa ou implícita, incluindo garantias de comercialização, adequação a um propósito específico, segurança ou não violação (consulte [LICENSE](LICENSE)).
> 2. **Uso Educacional, de Pesquisa e Lícito:** Este projeto destina-se estritamente a fins educacionais, pesquisa em segurança de redes e proteção legítima de privacidade pessoal. Você é **integral e exclusivamente responsável** por verificar e cumprir todas as leis e regulamentações locais, estaduais, nacionais e internacionais aplicáveis ao uso de VPNs, criptografia e rede Tor em sua jurisdição.
> 3. **Sem Garantia de Anonimato Absoluto:** Os mecanismos técnicos *fail-closed* na camada de rede (roteamento transparente via Tor, redirecionamento de DNS e bloqueio de IPv6/UDP) **não garantem anonimato absoluto**. Eles não impedem vazamentos na camada de aplicação, *fingerprinting* de navegador, correlação por contas autenticadas, comprometimento do dispositivo cliente, erros operacionais (OpSec) ou ataques de correlação global / nós de saída. Este projeto **não** passou por auditoria independente formal para cenários de alto risco ou risco à vida.
> 4. **Isenção Total dos Autores e Contribuidores:** Em nenhuma hipótese os autores, mantenedores ou contribuidores serão responsáveis por quaisquer danos diretos, indiretos, incidentais, especiais, exemplares ou consequenciais, perda de dados, exposição de rede, danos a hardware, interrupção de serviço ou consequências legais decorrentes do uso, incapacidade de uso ou mau uso deste software. **Você assume 100% dos riscos.**

---

## Visão Geral da Arquitetura

```text
                         INTERNET
                            │
                    IP Público / DuckDNS
                            │
                   ROTEADOR DOMÉSTICO
            (Portas UDP wg0 e wg-admin abertas)
                            │
                  RASPBERRY PI (ARM64)
                            │
            ┌───────────────┴───────────────┐
            │                               │
      WireGuard wg0                 WireGuard wg-admin
      (10.77.0.1/24)                  (10.88.0.1/24)
            │                               │
    nftables (inet torwg)      nftables (inet torgate_admin)
     • Bloqueia IPv6 e UDP ≠ 53     • Permite APENAS 10.88.0.1:8443
     • Bloqueia TCP 53 e forward    • Bloqueia demais portas e forward
            │                               │
      Tor TransPort (:9040)         TorGate HTTPS (:8443)
      Tor DNSPort   (:5353)                 │
            │                        Backend Go (~14 MB RSS)
        REDE TOR                  Tor ControlPort · SQLite · Peers
```

---

## Principais Recursos

- **Imagem Customizada (`TorGate OS`):** Gerada a partir do `RPi-Distro/pi-gen` oficial (Raspberry Pi OS Lite 64-bit Bookworm) via Docker ou GitHub Actions.
- **Zero Segredos Pré-Gravados:** O arquivo `.img.xz` distribuído **não contém** chaves WireGuard, certificados TLS, senhas administrativas ou tokens DuckDNS. Tudo é gerado localmente no primeiro boot.
- **Onboarding Web no Primeiro Boot:**
  - **Modo LAN:** Se houver cabo Ethernet ou Wi-Fi pré-configurado no Pi Imager, anuncia `http://torgate.local` via mDNS (`avahi-daemon`).
  - **Modo Hotspot:** Se estiver offline, escaneia redes Wi-Fi próximas, cria um ponto de acesso WPA2 temporário (`TorGate-Setup-XXXX`, senha `torgate-setup`, IP `10.99.0.1`) com portal cativo, coleta Wi-Fi + DDNS + portas + senha admin, exibe ambos os QR Codes (`wg0` e `wg-admin`) e se desativa permanentemente ao concluir.
- **Painel Web Leve em Go (`torgate`):** Binário estático único ARM64 com frontend embutido (`HTML/CSS/SVG/JS`), autenticação PBKDF2-HMAC-SHA256 (250 mil iterações), mapa de circuitos Tor em tempo real, histórico SQLite agregado por minuto e helper `sudo` restrito (`tor-gate-peer`) para criar e revogar peers (~13,8 MB RSS).
- **Automação de Resiliência:** Atualizador automático DuckDNS (`5 min`) e watchdog de velocidade de circuito Tor (`10 min`).

---

## Compatibilidade de Hardware

Imagem e binários únicos 64-bit (`aarch64`) direcionados para:
- **Raspberry Pi Zero 2 W** (512 MB de RAM — alvo principal com logs voláteis no `journald` e swap de 256 MB)
- **Raspberry Pi 3 B / 3 B+**
- **Raspberry Pi 4 Model B**
- **Raspberry Pi 5**

---

## Opção 1 (Recomendada): Imagem Customizada TorGate OS

### 1. Validar e Gerar Localmente (macOS / Linux com Docker)

Pré-requisitos: `go` (1.23+), `git`, `python3` e Docker com emulação ARM64 habilitada.

```bash
# Executar suíte de validação offline (lint, testes Go, cross-compile ARM64, testes do provisionador)
bash os-image/validate.sh

# Gerar imagem completa .img.xz via Docker pi-gen
bash os-image/build.sh --version 0.1.1
```

Os artefatos finais são gravados em `os-image/deploy/torgate-os-v0.1.1-arm64.img.xz` e `.sha256`. Também há build automático em [`.github/workflows/build-os-image.yml`](.github/workflows/build-os-image.yml).

### 2. Gravação e Primeiro Boot

1. Abra o **Raspberry Pi Imager** → escolha **Usar imagem personalizada** → selecione `torgate-os-v*-arm64.img.xz`.
2. *(Opcional)* Pré-configure seu Wi-Fi nas opções avançadas do Imager para iniciar direto em modo LAN (`http://torgate.local`).
3. Insira o cartão microSD e ligue o Raspberry Pi.
4. Acesse `http://torgate.local` (LAN) **ou** conecte-se ao Wi-Fi `TorGate-Setup-XXXX` (senha `torgate-setup`) e abra `http://10.99.0.1`.
5. Preencha o assistente, salve/escaneie ambos os QR Codes (`tor-vpn.conf` e `tor-admin.conf`), confira o fingerprint SHA-256 do TLS, encaminhe as duas portas UDP no roteador e clique em **Concluir e Ativar TorGate**.

Consulte [os-image/README.md](os-image/README.md) para detalhes completos da imagem.

---

## Opção 2: Instalação Manual no Raspberry Pi OS Lite (64-bit)

Em um Raspberry Pi OS Lite (64-bit) dedicado e limpo, com acesso SSH:

```bash
# 1. Instalar o gateway base WireGuard -> Tor fail-closed
sudo bash install.sh SEU_IP_PUBLICO_OU_DDNS

# 2. (Opcional) Configurar atualização automática do DuckDNS
sudo bash configure-duckdns.sh

# 3. Verificar proteções contra vazamentos
sudo bash test.sh

# 4. Compilar e instalar o painel HTTPS TorGate
cd torgate
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o torgate-linux-arm64 .
sudo bash scripts/install.sh
```

---

## Modelo de Segurança e Limitações

- **Roteamento Fail-Closed:** `net.ipv4.ip_forward = 0` e `net.ipv6.conf.all.forwarding = 0` permanecem desativados; clientes `wg0` nunca têm rota direta para a WAN.
- **Filtragem de Protocolos:** IPv6, UDP diferente da porta 53 (incluindo QUIC/HTTP3), TCP porta 53 e demais protocolos (ICMP, etc.) são descartados em `wg0`.
- **Plano Administrativo Isolado:** A interface `wg-admin` acessa **apenas** `10.88.0.1:8443`; SSH, `ControlPort` do Tor e encaminhamento WAN são bloqueados em `wg-admin`.
- **TLS Autoassinado:** Valide sempre o fingerprint SHA-256 exibido no assistente (`openssl x509 -noout -fingerprint -sha256 -in /etc/tor-gate/tls.crt`) antes de confiar no certificado no navegador.
- **Nunca Exponha Portas Internas:** Encaminhe apenas as portas UDP do WireGuard (padrão `51900` e `51821`) no roteador. Nunca exponha TCP `8443`, `9040`, `9050`, `9051`, `5353` ou SSH `22` na internet.

---

## Ferramentas Operacionais (TorGate OS)

- `sudo torgate-healthcheck` — Verifica serviços `systemd`, `wg0`/`wg-admin`, tabelas `nftables`, `ip_forward`, temperatura, RAM e teste SOCKS5 via Tor.
- `sudo torgate-update --binary /caminho/tor-gate --sha256 <HEX>` — Valida SHA-256 + cabeçalho ELF ARM64, atualiza o binário atomicamente e faz rollback automático se o serviço falhar.
- `sudo torgate-factory-reset` — Apaga chaves, certificados, senhas e métricas, retornando o dispositivo ao modo de primeiro boot.

---

## Contribuição e Licença

- Leia [CONTRIBUTING.md](CONTRIBUTING.md) antes de enviar um Pull Request.
- Reporte falhas de segurança de forma privada conforme [SECURITY.md](SECURITY.md).
- Distribuído sob a licença [MIT](LICENSE).
