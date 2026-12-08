[English](README.md) | [Português (BR)](README.pt-BR.md) | [Español](README.es.md) | [简体中文](README.zh-CN.md)

# Raspberry TorGate & TorGate OS

[![Licencia: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Plataforma](https://img.shields.io/badge/Platform-Raspberry%20Pi%20ARM64-c51a4a.svg)](#compatibilidad-de-hardware)
[![Versión Go](https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg)](torgate/go.mod)
[![Build TorGate OS](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml)
[![CI](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml)

**Raspberry TorGate** convierte una Raspberry Pi dedicada (incluida la **Raspberry Pi Zero 2 W** de 512 MB de RAM) en un *appliance* gateway **WireGuard → Tor** con arquitectura *fail-closed*, una VPN administrativa aislada (`wg-admin`), un panel HTTPS ligero en Go para telemetría y gestión de dispositivos, y una imagen personalizada reproducible (**TorGate OS**) sin secretos pregrabados.

---

> [!WARNING]
> ## Aviso Legal y Limitación de Responsabilidad
>
> **LEA DETENIDAMENTE ANTES DE USAR, COMPILAR O DESPLEGAR ESTE PROYECTO:**
>
> 1. **Se proporciona "TAL CUAL" (AS IS), sin garantías:** Este software, generador de imágenes, scripts y documentación se entregan **"TAL CUAL"**, sin garantía de ningún tipo, expresa o implícita, incluidas las garantías de comerciabilidad, idoneidad para un propósito particular, seguridad o no infracción (véase [LICENSE](LICENSE)).
> 2. **Uso Educativo, de Investigación y Lícito:** Este proyecto está destinado estrictamente a fines educativos, investigación en seguridad de redes y protección legítima de privacidad personal. Usted es **el único responsable** de verificar y cumplir todas las leyes y normativas locales, estatales, nacionales e internacionales aplicables al uso de VPN, cifrado y la red Tor en su jurisdicción.
> 3. **Sin Garantía de Anonimato Absoluto:** Los controles técnicos *fail-closed* en la capa de red (enrutamiento transparente a través de Tor, redirección DNS y bloqueo de IPv6/UDP) **no garantizan anonimato absoluto**. No pueden evitar fugas en la capa de aplicación, huellas digitales del navegador (*fingerprinting*), correlación por cuentas iniciadas, compromiso del dispositivo cliente, errores operativos (OpSec) ni correlación global o en nodos de salida. Este proyecto **no** ha sido sometido a una auditoría de seguridad independiente formal para entornos de alto riesgo o riesgo vital.
> 4. **Exención Total de Responsabilidad de Autores y Colaboradores:** En ningún caso los autores, mantenedores o colaboradores serán responsables por daños directos, indirectos, incidentales, especiales, ejemplares o consecuentes, pérdida de datos, exposición de red, daños de hardware, interrupción de servicio o consecuencias legales derivadas del uso, imposibilidad de uso o mal uso de este software. **Usted asume el 100% del riesgo.**

---

## Descripción General de la Arquitectura

```text
                         INTERNET
                            │
                    IP Pública / DuckDNS
                            │
                    ROUTER DOMÉSTICO
            (Puertos UDP wg0 y wg-admin abiertos)
                            │
                  RASPBERRY PI (ARM64)
                            │
            ┌───────────────┴───────────────┐
            │                               │
      WireGuard wg0                 WireGuard wg-admin
      (10.77.0.1/24)                  (10.88.0.1/24)
            │                               │
    nftables (inet torwg)      nftables (inet torgate_admin)
     • Bloquea IPv6 y UDP ≠ 53      • Permite SOLO 10.88.0.1:8443
     • Bloquea TCP 53 y forward     • Bloquea el resto y forward
            │                               │
      Tor TransPort (:9040)         TorGate HTTPS (:8443)
      Tor DNSPort   (:5353)                 │
            │                        Backend Go (~14 MB RSS)
         RED TOR                  Tor ControlPort · SQLite · Peers
```

---

## Características Principales

- **Imagen de Sistema Personalizada (`TorGate OS`):** Construida sobre `RPi-Distro/pi-gen` oficial (Raspberry Pi OS Lite 64-bit Bookworm) mediante Docker o GitHub Actions.
- **Cero Secretos Pregrabados:** La imagen `.img.xz` distribuida **no contiene** claves WireGuard, claves TLS, hashes de contraseña ni tokens de DuckDNS. Todo se genera localmente en el primer arranque.
- **Asistente Web en el Primer Arranque:**
  - **Modo LAN:** Si hay Ethernet o Wi-Fi preconfigurado en Raspberry Pi Imager, anuncia `http://torgate.local` vía mDNS (`avahi-daemon`).
  - **Modo Hotspot:** Si está sin conexión, escanea redes Wi-Fi cercanas, levanta un punto de acceso WPA2 temporal (`TorGate-Setup-XXXX`, contraseña `torgate-setup`, IP `10.99.0.1`) con portal cautivo, configura Wi-Fi + DDNS + puertos + contraseña de administrador, muestra ambos códigos QR (`wg0` y `wg-admin`) y se desactiva permanentemente al finalizar.
- **Panel Ligero en Go (`torgate`):** Binario estático único ARM64 con interfaz web integrada (`HTML/CSS/SVG/JS`), autenticación PBKDF2-HMAC-SHA256 (250.000 iteraciones), mapa de circuitos Tor en vivo, histórico SQLite por minuto y asistente `sudo` restringido (`tor-gate-peer`) para crear y revocar peers (~13,8 MB RSS).
- **Resiliencia Automatizada:** Actualizador automático DuckDNS (`5 min`) y watchdog de velocidad de circuitos Tor (`10 min`).

---

## Compatibilidad de Hardware

Imagen y binarios unificados de 64 bits (`aarch64`) orientados a:
- **Raspberry Pi Zero 2 W** (512 MB RAM — objetivo principal con logs volátiles en `journald` y swap de 256 MB)
- **Raspberry Pi 3 B / 3 B+**
- **Raspberry Pi 4 Model B**
- **Raspberry Pi 5**

---

## Opción 1 (Recomendada): Imagen Personalizada TorGate OS

### 1. Validar y Compilar Localmente (macOS / Linux con Docker)

Requisitos previos: `go` (1.23+), `git`, `python3` y Docker con emulación ARM64 habilitada.

```bash
# Ejecutar suite de validación offline (lint, tests Go, cross-compile ARM64, tests del aprovisionador)
bash os-image/validate.sh

# Compilar imagen completa .img.xz con pi-gen Docker
bash os-image/build.sh --version 0.1.1
```

Los artefactos generados se guardan en `os-image/deploy/torgate-os-v0.1.1-arm64.img.xz` y `.sha256`. También dispone de compilación automática en [`.github/workflows/build-os-image.yml`](.github/workflows/build-os-image.yml).

### 2. Grabación y Primer Arranque

1. Abra **Raspberry Pi Imager** → elija **Usar imagen personalizada** → seleccione `torgate-os-v*-arm64.img.xz`.
2. *(Opcional)* Preconfigure su Wi-Fi en los ajustes avanzados del Imager si prefiere el asistente por LAN (`http://torgate.local`).
3. Inserte la tarjeta microSD y encienda la Raspberry Pi.
4. Acceda a `http://torgate.local` (LAN) **o** conéctese al Wi-Fi `TorGate-Setup-XXXX` (contraseña `torgate-setup`) y abra `http://10.99.0.1`.
5. Complete el asistente, guarde/escanee ambos códigos QR (`tor-vpn.conf` y `tor-admin.conf`), verifique la huella SHA-256 TLS, reenvíe los dos puertos UDP en su router y pulse **Concluir e Ativar TorGate**.

Consulte [os-image/README.md](os-image/README.md) para la documentación detallada de la imagen.

---

## Opción 2: Instalación Manual en Raspberry Pi OS Lite (64-bit)

En una instalación limpia y dedicada de Raspberry Pi OS Lite (64-bit) con acceso SSH:

```bash
# 1. Instalar el gateway base WireGuard -> Tor fail-closed
sudo bash install.sh SU_IP_PUBLICA_O_DDNS

# 2. (Opcional) Configurar actualización automática DuckDNS
sudo bash configure-duckdns.sh

# 3. Verificar protecciones contra fugas
sudo bash test.sh

# 4. Compilar e instalar el panel HTTPS TorGate
cd torgate
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o torgate-linux-arm64 .
sudo bash scripts/install.sh
```

---

## Modelo de Seguridad y Limitaciones

- **Enrutamiento Fail-Closed:** `net.ipv4.ip_forward = 0` y `net.ipv6.conf.all.forwarding = 0` permanecen desactivados; `wg0` nunca tiene ruta directa hacia la WAN.
- **Filtrado de Protocolos:** IPv6, UDP distinto del puerto 53 (incluido QUIC/HTTP3), TCP puerto 53 y otros protocolos (ICMP, etc.) se descartan en `wg0`.
- **Plano Administrativo Aislado:** `wg-admin` solo puede acceder a `10.88.0.1:8443`; SSH, `ControlPort` de Tor y reenvío WAN están bloqueados en `wg-admin`.
- **TLS Autofirmado:** Verifique siempre la huella SHA-256 mostrada durante la configuración (`openssl x509 -noout -fingerprint -sha256 -in /etc/tor-gate/tls.crt`) antes de confiar en el certificado en el navegador.
- **No Exponga Puertos Internos:** Reenvíe únicamente los puertos UDP de WireGuard (por defecto `51900` y `51821`) en su router. Nunca exponga TCP `8443`, `9040`, `9050`, `9051`, `5353` ni SSH `22` a Internet.

---

## Herramientas Operativas (TorGate OS)

- `sudo torgate-healthcheck` — Comprueba servicios `systemd`, `wg0`/`wg-admin`, tablas `nftables`, `ip_forward`, temperatura, RAM y salida Tor SOCKS5.
- `sudo torgate-update --binary /ruta/tor-gate --sha256 <HEX>` — Verifica SHA-256 + cabecera ELF ARM64, actualiza atómicamente y revierte automáticamente si el servicio falla.
- `sudo torgate-factory-reset` — Borra claves, certificados, contraseñas y métricas, devolviendo el dispositivo al asistente de primer arranque.

---

## Contribución y Licencia

- Lea [CONTRIBUTING.md](CONTRIBUTING.md) antes de abrir un Pull Request.
- Informe fallos de seguridad de forma privada según [SECURITY.md](SECURITY.md).
- Publicado bajo la licencia [MIT](LICENSE).
