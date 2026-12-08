# TorGate — relatório de validação local

Data: 2026-11-04

## Aprovado no ambiente de desenvolvimento

- `go test ./...`: 3 testes de unidades aprovados, incluindo autenticação de senha PBKDF2, interpretação de circuitos e validação de nomes.
- Compilação Go Linux ARM64 estática (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`).
- `bash -n scripts/install.sh` e `bash -n scripts/healthcheck.sh`: sintaxe válida.
- `python3 -m py_compile scripts/tor-gate-peer`: sintaxe válida.
- `node --check web/app.js`: sintaxe válida.
- Endpoint HTTPS local (`GET /`): HTTP 200, certificado de teste local.

## Não testado / pendente no Raspberry Pi

- Provisionamento de peers, QR Code real e revogação sob sudoers/systemd.
- Tor ControlPort com cookie na instalação Debian real.
- Integração das regras do firewall existente e VPN administrativa.
- Acesso remoto por DuckDNS via 4G/5G.
- Teste end-to-end de bloqueio fail-closed, DNS e IPv6.
- Persistência SQLite usando o CLI instalado no Pi (sqlite3 ausente neste ambiente local).
- Medição de carga, temperatura e memória no Zero 2 W.
- Renderização end-to-end em navegador: impedida por restrição de acesso do navegador de automação a `localhost` e `file://` neste ambiente.

Não considerar a aplicação homologada para produção sem esses testes. O arquivo `scripts/healthcheck.sh` facilita o diagnóstico local.
