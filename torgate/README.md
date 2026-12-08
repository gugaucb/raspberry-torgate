# TorGate 0.1.0 — Gateway WireGuard → Tor

Painel web autohospedado para **Raspberry Pi Zero 2 W / Raspberry Pi OS Lite 64-bit**, integrado ao gateway `torwg-pi` anterior. Não substitui as regras existentes de `wg0` e não expõe a administração à internet.

## Conteúdo

- `torgate-linux-arm64`: backend HTTP(S) Go compilado para ARM64 (inclui frontend estático).
- `main.go`, `db.go`, `web/`: código-fonte auditável.
- `scripts/install.sh`: instalação supervisionada **no Raspberry Pi**, com verificação do gateway existente e backup.
- `scripts/tor-gate-peer`: helper restrito para adicionar, listar e revogar peers de `wg0`.
- `scripts/healthcheck.sh`: diagnóstico local sem alterar configurações.
- `docs/`: notas técnicas e limitações.

## Dependências e compatibilidade

Precisa de Raspberry Pi OS Lite 64 bits (`aarch64`), gateway `torwg-pi` previamente instalado e auditado, `wg0` funcional, `/etc/torwg/config.env`, arquivo `/etc/tor/torrc`, acesso administrativo ao Pi, internet e domínio DuckDNS configurado. Instala dependências do Debian via apt: `wireguard-tools`, `tor`, `nftables`, `qrencode`, `openssl`, `sqlite3`, `python3`, `sudo`. Não instala Docker, Node, React, Redis ou PostgreSQL.

**Revisão manual obrigatória:** este pacote foi compilado e testado de forma estática, **não foi implantado num Zero 2 W real**. A instalação reinicia o Tor para ativar a ControlPort e pode interromper conexões existentes. Faça backup e mantenha acesso SSH/console com plano de reversão.

## Instalação

Copie o ZIP ao Pi, extraia-o e execute:

```bash
unzip torgate.zip
cd torgate
sudo bash scripts/install.sh
```

O script não substitui `wg0.conf` nem altera a tabela `inet torwg`. Ele cria a interface administrativa `wg-admin` (`10.88.0.1/24`), porta UDP `51821`, com perfil inicial `10.88.0.2`. O gateway principal continua na porta UDP `51820`.

**Roteador:** encaminhe também a porta **UDP 51821** para o mesmo IP LAN do Pi. Não encaminhe `8443/TCP` (painel), `9051/TCP` (Tor ControlPort), `9040/TCP`, `9050/TCP` nem `5353/UDP`.

**QR Code administrativo:** no console seguro do Raspberry Pi, execute:

```bash
sudo qrencode -t ansiutf8 < /etc/tor-gate/admin-mobile.conf
```

Importe no WireGuard do celular. Após conectar o túnel **wg-admin**, abra no navegador: **https://10.88.0.1:8443**. O instalador produz certificado TLS autoassinado (SAN IP 10.88.0.1), que o navegador pode sinalizar como não confiável. Compare a impressão digital local `openssl x509 -in /etc/tor-gate/tls.crt -noout -fingerprint -sha256` e configure confiança de forma controlada. Nunca ignore aviso de certificado de uma origem desconhecida.

Há duas VPNs independentes: `wg0` (acesso Tor, sem LAN) e `wg-admin` (acessa apenas o painel). O endereço `10.88.0.1` não é publicado publicamente; a própria rede administrativa chega pela VPN.

## Funcionalidades

- Dashboard responsivo com temas claro/escuro, baseado na imagem aprovada.
- Mapa pontilhado vetorial produzido a partir da imagem de referência enviada, com curvas entre relays geolocalizados e marcador de fluxo; geo-localização em **centros de país**, não posição precisa.
- Circuitos e streams via Tor ControlPort autenticada por cookie; consulta a identificação/IP de relays quando disponível.
- `wg0`: taxas de RX/TX medidas em `/sys/class/net/wg0/statistics`; download é TX no Pi, upload é RX no Pi.
- Sonda periódica via SOCKS5 Tor até `check.torproject.org:443` para medir latência de conexão TCP e, quando possível, identificar o IP **da sonda**, não um IP de saída universal.
- Histórico agregado de até 7 dias via SQLite, gravado no máximo uma vez por minuto; visualização 15 min, 1 h, 6 h, 24 h e 7 dias.
- Status de Tor, WireGuard, DuckDNS, VPN administrativa e eventos locais.
- Gestão de peers de `wg0` **criados pelo TorGate**, com confirmação da senha e QR Code gerado localmente. Perfis privados não são armazenados para reexibição; só são enviados na resposta de criação. A revogação é permanente.
- HTTPS restrito a `10.88.0.1`, sessão HttpOnly/SameSite Strict, CSRF, rate-limit básico e senha PBKDF2.

## Limitações importantes

1. É uma versão inicial para **validação em hardware real**. Não há evidência de teste de ponta a ponta, auditoria de segurança externa ou medição de consumo no Pi.
2. O Tor geralmente possui múltiplos circuitos simultâneos. O mapa e os dados por circuito são uma observação da ControlPort; alguns circuitos internos ou de propósito especial não têm um nó de saída público. O IP da sonda é específico daquela conexão.
3. Não existe “ping ICMP via Tor” no painel: o indicador é tempo de estabelecimento de conexão TCP via Tor, e não RTT de ICMP nem latência de cada relay.
4. O Tor não transporta UDP genérico, ICMP nem QUIC. A segurança fail-closed depende **das regras já existentes do gateway**. O TorGate não as substitui nem as repara.
5. `wg0` já contém um peer inicial do instalador antigo. Ele continua funcionando, mas o painel gerencia revogação apenas de peers criados pelo TorGate (metadados em `/etc/tor-gate/peers.json`).
6. Países desconhecidos e relays sem localização verificável não recebem ponto no mapa. A projeção e longitude de países não representam posição física exata de cada relay.
7. Telemetria não mede banda individual por circuito; apenas contadores agregados de `wg0`.
8. O usuário administrativo pode abrir o TorGate somente com conectividade `wg-admin` e senha. A proteção por senha não substitui controles de exposição de rede.
9. O serviço requer `sudo` para invocar um helper restrito, mantido root-owned. Verifique `/etc/sudoers.d/tor-gate` e mantenha o helper protegido.

## Testes após instalar

```bash
sudo bash scripts/healthcheck.sh
sudo systemctl status tor-gate wg-quick@wg-admin tor@default --no-pager
sudo wg show wg-admin
sudo wg show wg0
sudo nft list table inet torwg
sudo nft list table inet torgate_admin
sudo journalctl -u tor-gate -n 40 --no-pager
```

Do 4G/5G, conecte `wg-admin`, abra `https://10.88.0.1:8443`, faça login, confirme estados. Depois conecte o perfil principal `wg0` **separadamente** e valide `https://check.torproject.org`. Em geral, um celular não mantém simultaneamente as duas VPNs WireGuard como túneis do sistema. Utilize outro aparelho ou alterne as conexões nos testes.

### Teste fail-closed (planejado)

Com acesso SSH local e autorização, pare o Tor, verifique que novos fluxos recebidos por `wg0` falham, restaure Tor e confirme o status. **Não desligue o firewall de `wg0` enquanto o túnel estiver ativo.**

```bash
sudo systemctl stop tor@default
# Teste no cliente wg0: não deve haver acesso externo direto.
sudo systemctl start tor@default
```

## Reversão

O instalador cria backup inicial em `/var/backups/tor-gate/preinstall-*`. Para desativar o painel sem tocar no gateway Tor:

```bash
sudo systemctl disable --now tor-gate
sudo systemctl disable --now wg-quick@wg-admin
sudo systemctl disable --now tor-gate-admin-filter
# Com wg-admin já parado, opcionalmente:
sudo nft delete table inet torgate_admin
```

Para reverter também a adição à ControlPort, **restaure manualmente o `/etc/tor/torrc` do backup correspondente**, confirme `tor --verify-config -f /etc/tor/torrc` e reinicie Tor. Não restaure indiscriminadamente `wg0.conf` se você cadastrou novos peers desde o backup.

## Segurança do token DuckDNS

O app não lê nem exibe o token DuckDNS. Apenas consulta o estado do timer `torwg-duckdns.timer` já instalado. Configure o DDNS diretamente com `configure-duckdns.sh` do pacote do gateway.

## Desenvolvimento

```bash
# Na máquina de desenvolvimento com Go 1.23+
go test ./...
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o torgate-linux-arm64 .
```
