[English](README.md) | [Português (BR)](README.pt-BR.md) | [Español](README.es.md) | [简体中文](README.zh-CN.md)

# Raspberry TorGate & TorGate OS

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Raspberry%20Pi%20ARM64-c51a4a.svg)](#hardware-compatibility)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg)](torgate/go.mod)
[![Build TorGate OS](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml)
[![CI](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml)

**Raspberry TorGate** turns a dedicated Raspberry Pi (including the 512 MB **Raspberry Pi Zero 2 W**) into a fail-closed **WireGuard → Tor** gateway appliance with an isolated administrative VPN (`wg-admin`), a lightweight HTTPS telemetry & peer-management dashboard written in Go, and a reproducible custom OS image (**TorGate OS**) with zero pre-baked secrets.

---

> [!WARNING]
> ## Legal Disclaimer & Limitation of Liability
>
> **READ CAREFULLY BEFORE USING, BUILDING, OR DEPLOYING THIS PROJECT:**
>
> 1. **Provided "AS IS" Without Warranty:** This software, OS image builder, scripts, and documentation are provided **"AS IS"**, without warranty of any kind, express or implied, including but not limited to the warranties of merchantability, fitness for a particular purpose, security, or non-infringement (see [LICENSE](LICENSE)).
> 2. **Educational, Research, and Lawful Use Only:** This project is intended strictly for educational purposes, network security research, and lawful personal privacy protection. You are **solely responsible** for verifying and complying with all applicable local, state, national, and international laws and regulations regarding VPNs, encryption, and Tor usage in your jurisdiction.
> 3. **No Guarantee of Absolute Anonymity:** Technical network-layer fail-closed controls (transparent Tor routing, DNS redirection, and IPv6/UDP blocking) **do not guarantee absolute anonymity**. They cannot prevent application-layer leaks, browser fingerprinting, logged-in account correlation, endpoint compromise, operational security (OpSec) mistakes, or global/exit-node traffic correlation. This project has **not** undergone a formal independent security audit for high-risk or life-critical environments.
> 4. **Zero Liability of Authors and Contributors:** In no event shall the authors, maintainers, or contributors be held liable for any direct, indirect, incidental, special, exemplary, or consequential damages, loss of data, network exposure, hardware damage, service disruption, or legal consequences arising out of the use, inability to use, or misuse of this software. **You assume 100% of the risk.**

---

## Architecture Overview

```text
                         INTERNET
                            │
                    Public IP / DuckDNS
                            │
                      HOME ROUTER
               (UDP wg0 & wg-admin forwarded)
                            │
                  RASPBERRY PI (ARM64)
                            │
            ┌───────────────┴───────────────┐
            │                               │
      WireGuard wg0                 WireGuard wg-admin
      (10.77.0.1/24)                  (10.88.0.1/24)
            │                               │
    nftables (inet torwg)      nftables (inet torgate_admin)
     • Drop IPv6 & non-53 UDP       • Allow 10.88.0.1:8443 ONLY
     • Drop TCP 53 & forward        • Drop all other ports & forward
            │                               │
      Tor TransPort (:9040)         TorGate HTTPS (:8443)
      Tor DNSPort   (:5353)                 │
            │                        Go Backend (~14 MB RSS)
        TOR NETWORK               Tor ControlPort · SQLite · Peers
```

---

## Key Features

- **Custom OS Image (`TorGate OS`):** Built from official `RPi-Distro/pi-gen` (Raspberry Pi OS Lite 64-bit Bookworm) via Docker or GitHub Actions.
- **Zero Pre-Baked Secrets:** The distributed `.img.xz` contains **no** WireGuard keys, TLS keys, admin password hashes, or DuckDNS tokens. Everything is generated uniquely on the device during first boot.
- **Zero-Touch First-Boot Onboarding:**
  - **LAN Mode:** If Ethernet or Imager-configured Wi-Fi has a global IPv4 address, advertises `http://torgate.local` via mDNS (`avahi-daemon`).
  - **Hotspot Mode:** If offline, scans nearby Wi-Fi networks, creates a temporary WPA2 AP (`TorGate-Setup-XXXX`, passphrase `torgate-setup`, IP `10.99.0.1`) with a captive portal, configures Wi-Fi + DDNS + ports + admin password, displays both WireGuard QR codes (`wg0` and `wg-admin`), and permanently disables itself upon completion.
- **Lightweight Go Dashboard (`torgate`):** Single static ARM64 binary with embedded frontend assets (`HTML/CSS/SVG/JS`), PBKDF2-HMAC-SHA256 (250k iterations) authentication, live Tor circuit visualization, 1-minute SQLite traffic aggregation, and restricted `sudo` helper (`tor-gate-peer`) for atomic peer creation and revocation (~13.8 MB RSS).
- **Automated Resilience:** Integrated DuckDNS updater timer (`5m`) and Tor circuit speed watchdog timer (`10m`).

---

## Hardware Compatibility

Unified 64-bit (`aarch64`) image and binaries tested/targeted for:
- **Raspberry Pi Zero 2 W** (512 MB RAM — primary target with volatile journald logs and 256 MB swap tuning)
- **Raspberry Pi 3 B / 3 B+**
- **Raspberry Pi 4 Model B**
- **Raspberry Pi 5**

---

## Option 1 (Recommended): TorGate OS Custom Image

### 1. Validate & Build Locally (macOS / Linux with Docker)

Prerequisites: `go` (1.23+), `git`, `python3`, and Docker with ARM64 emulation enabled.

```bash
# Run offline validation suite (lint, Go tests, ARM64 cross-compile, provisioner tests)
bash os-image/validate.sh

# Build full .img.xz image via pi-gen Docker
bash os-image/build.sh --version 0.1.1
```

Output artifacts are written to `os-image/deploy/torgate-os-v0.1.1-arm64.img.xz` and `.sha256`. You can also build releases automatically via [`.github/workflows/build-os-image.yml`](.github/workflows/build-os-image.yml).

### 2. Flash & First Boot

1. Open **Raspberry Pi Imager** → choose **Use custom** → select `torgate-os-v*-arm64.img.xz`.
2. *(Optional)* Pre-configure Wi-Fi in Imager settings if you prefer LAN onboarding (`http://torgate.local`).
3. Insert the microSD card and power on the Raspberry Pi.
4. Connect to `http://torgate.local` (LAN) **or** join Wi-Fi `TorGate-Setup-XXXX` (password `torgate-setup`) and open `http://10.99.0.1`.
5. Complete the wizard, scan/save both WireGuard QR codes (`tor-vpn.conf` and `tor-admin.conf`), note the TLS SHA-256 fingerprint, forward the two UDP ports on your router, and click **Concluir e Ativar TorGate**.

See [os-image/README.md](os-image/README.md) for full image documentation.

---

## Option 2: Manual Installation on Existing Raspberry Pi OS Lite (64-bit)

On a dedicated, clean Raspberry Pi OS Lite (64-bit) host with SSH access:

```bash
# 1. Install the base WireGuard -> Tor fail-closed gateway
sudo bash install.sh YOUR_PUBLIC_IP_OR_DDNS

# 2. (Optional) Configure DuckDNS auto-updates
sudo bash configure-duckdns.sh

# 3. Verify gateway leak protections
sudo bash test.sh

# 4. Cross-compile and install the TorGate HTTPS dashboard
cd torgate
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o torgate-linux-arm64 .
sudo bash scripts/install.sh
```

---

## Security Model & Limitations

- **Fail-Closed Routing:** `net.ipv4.ip_forward = 0` and `net.ipv6.conf.all.forwarding = 0` remain disabled; `wg0` cannot route directly to the WAN interface.
- **Protocol Filtering:** IPv6, non-53 UDP (including QUIC/HTTP3), TCP port 53, and ICMP/other protocols are dropped on `wg0`.
- **Isolated Admin Plane:** `wg-admin` can reach **only** `10.88.0.1:8443`; SSH, Tor `ControlPort`, and WAN forwarding are blocked on `wg-admin`.
- **Self-Signed TLS:** Always verify the SHA-256 certificate fingerprint shown during setup (`openssl x509 -noout -fingerprint -sha256 -in /etc/tor-gate/tls.crt`) before trusting it in your browser.
- **Never Expose Internal Ports:** Forward only your WireGuard UDP ports (default `51900` and `51821`) on your router. Never expose TCP `8443`, `9040`, `9050`, `9051`, `5353`, or SSH `22` to the public Internet.

---

## Operational Tools (TorGate OS)

- `sudo torgate-healthcheck` — Inspects systemd units, `wg0`/`wg-admin`, `nftables` tables, `ip_forward`, CPU temperature, RAM, and SOCKS5 Tor exit check.
- `sudo torgate-update --binary /path/to/tor-gate --sha256 <HEX>` — Verifies SHA-256 + ARM64 ELF header, swaps binary atomically, and rolls back automatically if the service fails to restart.
- `sudo torgate-factory-reset` — Wipes all keys, certificates, passwords, and metrics, returning the device to first-boot setup mode.

---

## Contributing & License

- Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a Pull Request.
- Report security issues privately as described in [SECURITY.md](SECURITY.md).
- Released under the [MIT License](LICENSE).
