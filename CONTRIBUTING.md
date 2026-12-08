# Contributing to Raspberry TorGate

Thank you for considering contributing to **Raspberry TorGate**!

## Pre-Submission Checklist

1. **Never commit secrets or personal infrastructure details:**
   - Do not include WireGuard private/public keys, `.conf` client profiles, TLS keys, password hashes, DuckDNS tokens, personal hostnames, or private LAN IP ranges.
2. **Run the full validation suite before opening a Pull Request:**
   ```bash
   bash os-image/validate.sh
   ```
   This verifies:
   - `pi-gen` stage layout and executable permissions
   - Bash syntax (`bash -n`) and Python bytecode compilation (`py_compile`)
   - Static secret/IP leak checks
   - Go unit tests (`torgate/` and `os-image/setup-wizard/`)
   - ARM64 static cross-compilation (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`)
   - Provisioning engine unit tests (`os-image/tests/test_apply_config.py`)
3. **Preserve fail-closed behavior:**
   - Any change to `nftables`, `torrc`, `sysctl`, or `systemd` unit ordering must preserve `ip_forward=0`, IPv6 drop on `wg0`, and `wg-admin` isolation.
4. **Respect 512 MB RAM constraints:**
   - The primary target is the **Raspberry Pi Zero 2 W**. Keep memory footprint minimal and avoid heavy runtimes or unnecessary background daemons.

## Pull Request Process

1. Fork the repository and create a feature branch from `main`.
2. Make focused, well-tested changes.
3. Update relevant documentation (`README*.md` / `os-image/README.md`) when behavior or CLI flags change.
4. Open a Pull Request describing what changed, why, and how it was tested.
