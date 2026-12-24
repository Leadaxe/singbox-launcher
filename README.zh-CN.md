# Sing-Box Launcher — sing-box 图形界面客户端，支持 Windows、macOS 和 Linux（需从源码构建）

**🌐 语言**：[English](README.md) | [Русский](README.ru.md) | 简体中文

[![最新版本](https://img.shields.io/github/v/release/Leadaxe/singbox-launcher?label=release)](https://github.com/Leadaxe/singbox-launcher/releases/latest)
[![下载量](https://img.shields.io/github/downloads/Leadaxe/singbox-launcher/total?label=downloads)](https://github.com/Leadaxe/singbox-launcher/releases)
[![Stars](https://img.shields.io/github/stars/Leadaxe/singbox-launcher?style=flat&label=stars)](https://github.com/Leadaxe/singbox-launcher)
[![许可证](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)
[![赞助](https://img.shields.io/badge/Sponsor-%E2%9D%A4-ea4aaa?logo=githubsponsors&logoColor=white)](https://github.com/sponsors/Leadaxe)

**Sing-Box Launcher** 是一款免费开源的桌面 VPN / 代理客户端，为 [sing-box](https://sing-box.sagernet.org/) 提供图形界面。粘贴订阅地址或节点链接，选择哪些流量走哪个节点，然后点击 **Start** 即可。它适合不想手写 `config.json` 的用户，也适合需要完整路由和 DNS 规则的用户。程序使用 [sing-box-lx](https://github.com/Leadaxe/sing-box-lx) 内核，它是 sing-box 的分支，增加了 XHTTP 传输和 AmneziaWG 2.0。共支持 18 种协议，包括 VLESS、VMess、Trojan、Shadowsocks、Hysteria2、TUIC、WireGuard / AmneziaWG、OpenVPN 和 Tailscale。

> 程序界面只有英文和俄文，没有中文界面。下文中的按钮和标签页名称均按英文界面书写。

## 下载

**[下载最新版本](https://github.com/Leadaxe/singbox-launcher/releases/latest)**，并按系统选择文件：

| 系统 | 文件或命令 |
| --- | --- |
| Windows 10 / 11 x64，安装程序（推荐） | `singbox-launcher-<版本>-win64-setup.exe` |
| Windows 10 / 11 x64，便携版 | `…-win64-full.zip`（已包含内核）或 `…-win64.zip`（在程序内下载内核） |
| Windows 7（x86 / x64） | `…-win7-32.zip` |
| macOS 12 及以上（Intel），macOS 13 及以上（Apple Silicon） | `…-macos.zip` 或[安装脚本](README.md#macos-1) |
| macOS 10.13–11（Intel） | `…-macos-catalina.zip` |
| macOS，[Homebrew](https://github.com/Leadaxe/homebrew-tap) | `brew install --cask leadaxe/tap/singbox-launcher` |
| Linux | 不提供预编译版本，请[从源码构建](docs/BUILD_LINUX.md) |

安装文件没有开发者证书签名，首次运行时 Windows 或 macOS 可能会弹出警告。处理方法见英文文档的 [Installation](README.md#installation) 一节。

## 生态

- **[L×Box（Android）](https://github.com/Leadaxe/LxBox)**：同一作者开发的手机客户端，使用同一内核。下载：[Google Play](https://play.google.com/store/apps/details?id=com.leadaxe.lxbox) · [F-Droid](https://f-droid.org/packages/com.leadaxe.lxbox/) · [GitHub](https://github.com/Leadaxe/LxBox/releases/latest)。
- **[sing-box-lx](https://github.com/Leadaxe/sing-box-lx)**：两个客户端共用的内核。

订阅、节点、规则和 DNS 设置可以通过一个文件在手机和电脑之间迁移：**Configurator → Final → Backup**。

---

![Sing-Box Launcher：配置器和主窗口（旧版本截图）](docs/screenshots/06-traffic-profiler.png)

*左侧为配置器中的订阅列表，右侧为主窗口。截图来自 2026 年 5 月的版本，当前版本的标签页有所不同。*

## 主要功能

- **订阅与单个节点混用**：订阅地址和 `vless://`、`vmess://` 等链接可以放在同一份配置里，订阅会自动更新。
- **XHTTP 传输**：可用于 VLESS、VMess 和 Trojan 节点。
- **WireGuard 与 AmneziaWG 2.0**：支持导入 `wireguard://`、`awg://`、Amnezia `vpn://` 链接以及 `.conf` 文件内容。
- **OpenVPN**：支持导入 `.ovpn` 文件、粘贴的配置文本或提供该配置的订阅，也可以在 **Add server** → OpenVPN 中填写表单。
- **Tailscale**：程序可作为节点加入你的 tailnet，无需安装 Tailscale 客户端。
- **免费 WARP 节点**：节点列表为空时，可一键注册 Cloudflare WARP 账号，并自动检测可用的接入地址。
- **路由规则**：可按域名、IP、端口、进程和 GeoIP / GeoSite 规则集分流；预设规则勾选即可启用。
- **链式代理**：流量可以依次经过多个节点。
- **自动选择节点**：四种模式，分别为最快节点、负载均衡、故障前保持当前节点、按优先级故障转移。
- **DNS**：支持 UDP、TCP、DoT、DoH、DoQ 和 DoH3，可为指定域名选择不同的 DNS 服务器。
- **TUN 与系统代理**：TUN 模式接管整个系统的流量，需要管理员权限；在 Windows 上，系统代理模式不需要该权限。
- **流量分析（Traffic Profiler）**：显示每个进程连接了哪些地址，以及经过哪个出站。
- **诊断工具**：通过指定节点进行 STUN（UDP）测试，查看程序日志和内核日志。
- **远程设备管理**：在 **Remote** 标签页中管理路由器、VPS 或另一台 Mac 上的内核，每台设备有独立的配置。
- **本地 HTTP API**：仅监听 `127.0.0.1`，使用令牌认证，默认关闭，可用于脚本和自动化。

## 快速开始

1. 下载并安装适合你系统的版本。
2. 打开程序，如果尚未安装内核，在 **Local** 标签页点击 **Download**。
3. 点击 **Configurator**，在 **Sources** 标签页粘贴订阅地址，检查其余标签页后点击 **Save**。
4. 回到 **Local** 标签页，点击 **Start**。

## 更多文档

完整的功能说明、安装步骤和常见问题见[英文 README](README.md)，其余文档见 [docs/](docs/README.md)（英文）。

- 问题反馈：[GitHub Issues](https://github.com/Leadaxe/singbox-launcher/issues)
- Telegram：[@singbox_launcher](https://t.me/singbox_launcher)

## 赞助

启动器免费，在业余时间开发。如果它对你有帮助，可以通过 [GitHub Sponsors](https://github.com/sponsors/Leadaxe) 支持这项工作：银行卡支付，按月或一次性均可。

## 许可证

GNU General Public License v3.0，见 [LICENSE](LICENSE)。本项目独立开发，与 sing-box 上游项目无隶属关系。
