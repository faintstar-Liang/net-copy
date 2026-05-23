# net-copy

`net-copy` provides a small LAN file copy command, `ncp`, for copying a file or directory from the current device to another paired device.

## Build

```sh
go build -o ncp ./cmd/ncp
```

## Quick Start

On the receiving device:

```sh
ncp daemon start --background
ncp pair-code
```

On the sending device:

```sh
ncp pair <receiver-name-or-host:port> --code XXXX-XXXX-XXXX --as receiver
ncp ./file.txt receiver:~/file.txt
ncp ./dir receiver:~/backup --force
```

## Commands

- `ncp <src> <device>:<remote-path> [--force]`
- `ncp daemon run|start|stop|status [--background] [--listen host:port]`
- `ncp autostart enable|disable|status`
- `ncp pair-code [--ttl 5m]`
- `ncp pair <device-or-host:port> --code <code> [--as <alias>]`
- `ncp diag <device-or-host:port>`
- `ncp devices`
- `ncp devices add <alias> <host:port>` records a static address hint; copying still requires `ncp pair`.
- `ncp unpair <alias>`
- `ncp config get|set <key> [value]`

The implementation is intentionally self-contained and uses only Go's standard library. LAN discovery uses an embedded UDP multicast discovery protocol with static `host:port` fallback, so it can run on embedded Linux/BusyBox/OpenWrt systems without Avahi, systemd, or service registration support.

Security model: `pair-code` opens a short-lived one-time pairing window. After pairing, transfers use TLS 1.3 with the receiver certificate pinned to the paired device key, and copy requests are signed by the sender key saved during pairing.

## 中文文档

- [中文说明](docs/zh/usage.md)
- [跨平台编译指南](docs/zh/cross-build.md)
- [常见问题](docs/zh/faq.md)
