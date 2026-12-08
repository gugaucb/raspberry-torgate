# Changelog — TORGate

## [0.1.1] — 2026-11-04

### Corrigido
- **`scripts/tor-gate-peer`:** Corrigida a porta hardcoded `51820` no perfil de provisionamento WireGuard para utilizar a porta configurada no servidor (`51900`, obtida dinamicamente de `/etc/torwg/config.env` ou `wg0.conf`).
- **`scripts/install.sh`:**
  - Corrigido conflito no sandbox do systemd: alterado `RestrictSUIDSGID=true` para `RestrictSUIDSGID=false` em `tor-gate.service`, permitindo a execução do helper `sudo` restrito.
  - Corrigido posicionamento de `StartLimitIntervalSec=120` para a seção `[Unit]`.
  - Removidos comentários inline na linha `NoNewPrivileges=false` que impediam a interpretação correta pelo systemd.
  - Eliminada a duplicação na criação do serviço de firewall `tor-gate-admin-filter.service`.
  - Adicionado suporte a execução não-interativa através das variáveis de ambiente `TG_NONINTERACTIVE=1` e `TG_PASSWORD`.
- **`web/style.css` & `web/app.js`:** Adicionado suporte a `@media (prefers-reduced-motion: reduce)` e detecção via JavaScript para desativar animações no mapa-múndi de circuitos em clientes com sensibilidade a movimento.
- **`main_test.go`:** Adicionados testes unitários para verificação de rate-limiting em `/api/login`, parsing de circuitos com dados vazios/malformados e validação do mapa de centróides de geolocalização.

### Otimizações
- Binário ARM64 recompilado estaticamente com Go 1.27 (`-trimpath -ldflags="-s -w"`), embutindo os assets frontend estáticos atualizados.
- Processo otimizado com footprint de memória de apenas 13.8 MB RSS no Raspberry Pi Zero 2 W.

