# Security Policy

## Architecture Summary

Raspberry TorGate implements a two-interface fail-closed network model:

1. **Anonymous Traffic Tunnel (`wg0`, `10.77.0.0/24`)**:
   - All IPv4 TCP traffic is transparently redirected via `nftables` (`inet torwg`) to Tor `TransPort` (`10.77.0.1:9040`).
   - All IPv4 UDP port `53` traffic is redirected to Tor `DNSPort` (`10.77.0.1:5353`).
   - IPv6, non-53 UDP (e.g., QUIC), TCP port `53`, non-TCP/UDP protocols, and direct forwarding (`ip_forward=0`) are explicitly dropped.
2. **Isolated Admin Tunnel (`wg-admin`, `10.88.0.0/24`)**:
   - Only HTTPS (`10.88.0.1:8443`) is permitted by `nftables` (`inet torgate_admin`).
   - All forwarding and other local ports (including SSH and Tor ControlPort) are dropped.
3. **Zero Pre-Baked Secrets (`TorGate OS`)**:
   - The custom OS image ships without WireGuard keys, TLS certificates, admin password hashes, or DuckDNS tokens. Every secret is generated locally during first-boot provisioning.

## Supported Versions

| Version / Component | Supported |
|---|---|
| `TorGate OS` (`os-image/`) | Yes (current `main` branch) |
| `torgate` v0.1.x | Yes |

## Reporting a Vulnerability

**Do not open a public GitHub issue for active security vulnerabilities.**

Please report suspected vulnerabilities privately using **GitHub Security Advisories** in this repository (`Security` -> `Advisories` -> `Report a vulnerability`), including:
- Affected component (`os-image/`, `torgate/`, firewall rules, first-boot scripts).
- Clear reproduction steps or proof-of-concept.
- Potential impact (e.g., traffic leak, privilege escalation, authentication bypass).

## Threat-Model Limitations

Even when configured properly, TorGate **cannot** protect against:
- Application-layer identity leaks (logged-in accounts, cookies, browser fingerprinting, WebRTC/app metadata).
- Endpoint compromise on client devices or the Raspberry Pi host itself.
- Global passive adversaries or Tor exit-node traffic correlation.
- Misconfigured router port forwarding or accepting unverified self-signed TLS certificates without checking the SHA-256 fingerprint.

This project has **not** undergone a formal third-party cryptographic or operational audit for high-risk or life-critical environments. Use at your own risk.
