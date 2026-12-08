[English](README.md) | [Português (BR)](README.pt-BR.md) | [Español](README.es.md) | [简体中文](README.zh-CN.md)

# Raspberry TorGate & TorGate OS

[![许可证: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![平台](https://img.shields.io/badge/Platform-Raspberry%20Pi%20ARM64-c51a4a.svg)](#硬件兼容性)
[![Go 版本](https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg)](torgate/go.mod)
[![Build TorGate OS](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/build-os-image.yml)
[![CI](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml/badge.svg)](https://github.com/gugaucb/raspberry-torgate/actions/workflows/ci.yml)

**Raspberry TorGate** 可将专用 Raspberry Pi（包括 512 MB 内存的 **Raspberry Pi Zero 2 W**）打造为具备故障安全（*fail-closed*）机制的 **WireGuard → Tor** 网关设备，提供隔离的管理 VPN（`wg-admin`）、基于 Go 编写的轻量级 HTTPS 遥测与设备管理面板，以及零预置密钥的可复现定制系统镜像（**TorGate OS**）。

---

> [!WARNING]
> ## 法律免责声明与责任限制
>
> **在使用、构建或部署本项目之前，请仔细阅读以下条款：**
>
> 1. **按“现状”（AS IS）提供，不作任何保证：** 本软件、系统镜像构建脚本、配置文件和文档均按**“现状”**提供，不附带任何明示或暗示的保证，包括但不限于适销性、特定用途适用性、安全性或不侵权的保证（详见 [LICENSE](LICENSE)）。
> 2. **仅限教育、研究与合法用途：** 本项目严格用于教育、网络安全研究以及合法的个人隐私保护。您**自行承担全部责任**，确保了解并遵守您所在司法管辖区关于 VPN、加密技术及 Tor 网络的所有适用地方、国家及国际法律法规。
> 3. **不保证绝对匿名：** 网络层的故障安全技术控制（Tor 透明代理、DNS 重定向及 IPv6/UDP 拦截）**无法保证绝对匿名**。其无法阻止应用层泄漏、浏览器指纹识别、已登录账号关联、客户端设备被入侵、操作安全（OpSec）失误或全局流量/出口节点关联攻击。本项目**尚未**针对高风险或危及生命的环境进行正式的独立安全审计。
> 4. **作者与贡献者免责：** 在任何情况下，作者、维护者或贡献者均不对因使用、无法使用或滥用本软件而导致的任何直接、间接、附带、特殊、惩戒性或后果性损害、数据丢失、网络暴露、硬件损坏、服务中断或法律后果承担任何责任。**您自行承担 100% 的使用风险。**

---

## 架构概览

```text
                         互联网 (INTERNET)
                            │
                    公网 IP / DuckDNS
                            │
                      家用路由器
              (仅转发 UDP wg0 与 wg-admin 端口)
                            │
                  RASPBERRY PI (ARM64)
                            │
            ┌───────────────┴───────────────┐
            │                               │
      WireGuard wg0                 WireGuard wg-admin
      (10.77.0.1/24)                  (10.88.0.1/24)
            │                               │
    nftables (inet torwg)      nftables (inet torgate_admin)
     • 丢弃 IPv6 与非 53 UDP        • 仅允许访问 10.88.0.1:8443
     • 丢弃 TCP 53 与直连转发       • 丢弃其他所有端口与转发
            │                               │
      Tor TransPort (:9040)         TorGate HTTPS (:8443)
      Tor DNSPort   (:5353)                 │
            │                        Go 后端 (~14 MB RSS)
         TOR 网络                 Tor ControlPort · SQLite · Peers
```

---

## 核心特性

- **定制系统镜像（`TorGate OS`）：** 基于官方 `RPi-Distro/pi-gen`（Raspberry Pi OS Lite 64-bit Bookworm），可通过 Docker 或 GitHub Actions 一键构建。
- **零预置密钥：** 发布的 `.img.xz` 镜像中**不包含**任何 WireGuard 密钥、TLS 证书密钥、管理员密码哈希或 DuckDNS 令牌。所有机密信息均在设备首次启动时于本地唯一生成。
- **首次启动 Web 引导向导：**
  - **LAN 模式：** 若通过网线或 Raspberry Pi Imager 预配置的 Wi-Fi 获取到全局 IPv4，将通过 mDNS（`avahi-daemon`）广播 `http://torgate.local`。
  - **热点模式：** 若未联网，向导会先扫描周围 Wi-Fi，随后开启临时 WPA2 热点（`TorGate-Setup-XXXX`，密码 `torgate-setup`，IP `10.99.0.1`）及强制门户（Captive Portal），引导配置家庭 Wi-Fi、DDNS、UDP 端口和管理员密码，生成并展示两个 WireGuard 二维码（`wg0` 与 `wg-admin`），完成后永久停用向导服务。
- **轻量级 Go 管理面板（`torgate`）：** 静态编译的单一 ARM64 二进制文件，内置前端资源（`HTML/CSS/SVG/JS`）、PBKDF2-HMAC-SHA256（25 万次迭代）认证、实时 Tor 链路可视化、按分钟聚合的 SQLite 流量记录，以及受限的 `sudo` 辅助脚本（`tor-gate-peer`），内存占用仅约 13.8 MB RSS。
- **自动化恢复：** 内置 DuckDNS 自动更新定时器（每 5 分钟）与 Tor 链路速率监控重启定时器（每 10 分钟）。

---

## 硬件兼容性

统一 64 位（`aarch64`）系统镜像及二进制文件，适配以下机型：
- **Raspberry Pi Zero 2 W**（512 MB 内存 — 核心优化目标，启用内存型 `journald` 日志与 256 MB 交换空间）
- **Raspberry Pi 3 B / 3 B+**
- **Raspberry Pi 4 Model B**
- **Raspberry Pi 5**

---

## 方案一（推荐）：TorGate OS 定制系统镜像

### 1. 本地验证与构建（支持 macOS / Linux + Docker）

环境依赖：`go`（1.23+）、`git`、`python3` 以及开启 ARM64 模拟支持的 Docker。

```bash
# 运行离线校验套件（语法检查、Go 单元测试、ARM64 交叉编译及配置器测试）
bash os-image/validate.sh

# 通过 pi-gen Docker 构建完整 .img.xz 镜像
bash os-image/build.sh --version 0.1.1
```

构建产物输出至 `os-image/deploy/torgate-os-v0.1.1-arm64.img.xz` 与 `.sha256`。亦可通过 [`.github/workflows/build-os-image.yml`](.github/workflows/build-os-image.yml) 在 GitHub Actions 中自动构建发布。

### 2. 烧录与首次启动

1. 打开 **Raspberry Pi Imager** → 选择 **Use custom（使用自定义镜像）** → 选中 `torgate-os-v*-arm64.img.xz`。
2. *(可选)* 如希望直接通过局域网完成引导（`http://torgate.local`），可在 Imager 高级设置中预先填入 Wi-Fi 凭据。
3. 插入 microSD 卡并为 Raspberry Pi 通电。
4. 访问 `http://torgate.local`（LAN 模式）**或**连接临时热点 `TorGate-Setup-XXXX`（密码 `torgate-setup`）并访问 `http://10.99.0.1`。
5. 按向导完成配置，扫描或下载两个 WireGuard 配置文件（`tor-vpn.conf` 和 `tor-admin.conf`），记录 TLS SHA-256 指纹，在路由器中转发两个 UDP 端口，最后点击 **Concluir e Ativar TorGate**。

更多镜像细节请参阅 [os-image/README.md](os-image/README.md)。

---

## 方案二：在现有 Raspberry Pi OS Lite (64-bit) 手动安装

在干净、专用的 Raspberry Pi OS Lite (64-bit) 主机上通过 SSH 执行：

```bash
# 1. 安装基础 WireGuard -> Tor 故障安全网关
sudo bash install.sh 您的公网IP或DDNS域名

# 2. (可选) 配置 DuckDNS 自动更新
sudo bash configure-duckdns.sh

# 3. 校验防泄漏规则
sudo bash test.sh

# 4. 交叉编译并安装 TorGate HTTPS 管理面板
cd torgate
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o torgate-linux-arm64 .
sudo bash scripts/install.sh
```

---

## 安全模型与局限性

- **故障安全路由：** 保持 `net.ipv4.ip_forward = 0` 与 `net.ipv6.conf.all.forwarding = 0` 关闭状态，`wg0` 无法直接转发流量至 WAN 接口。
- **协议过滤：** 在 `wg0` 上显式丢弃 IPv6、非 53 端口 UDP（含 QUIC/HTTP3）、TCP 53 端口及其他非 TCP/UDP 协议（如 ICMP）。
- **管理面隔离：** `wg-admin` 仅允许访问 `10.88.0.1:8443`；SSH、Tor `ControlPort` 及 WAN 转发在 `wg-admin` 上均被拦截。
- **自签名 TLS 证书：** 在浏览器信任证书前，务必核对首次配置时显示的 SHA-256 指纹（`openssl x509 -noout -fingerprint -sha256 -in /etc/tor-gate/tls.crt`）。
- **严禁暴露内部端口：** 仅在路由器中转发 WireGuard UDP 端口（默认 `51900` 与 `51821`）。切勿将 TCP `8443`、`9040`、`9050`、`9051`、`5353` 或 SSH `22` 暴露到公网。

---

## 运维工具（TorGate OS）

- `sudo torgate-healthcheck` — 检查 `systemd` 服务状态、`wg0`/`wg-admin` 接口、`nftables` 防火墙、`ip_forward`、CPU 温度、内存及 Tor SOCKS5 出口连通性。
- `sudo torgate-update --binary /路径/tor-gate --sha256 <HEX>` — 校验 SHA-256 与 ARM64 ELF 文件头，原子替换二进制并在启动失败时自动回滚。
- `sudo torgate-factory-reset` — 清除所有密钥、证书、密码与监控数据，将设备恢复至首次启动向导状态。

---

## 参与贡献与开源协议

- 提交 Pull Request 前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 请按照 [SECURITY.md](SECURITY.md) 中的说明私下报告安全漏洞。
- 本项目基于 [MIT License](LICENSE) 开源。
