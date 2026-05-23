# net-copy 中文说明

`net-copy` 提供一个类似 `cp` 的局域网文件复制命令 `ncp`。它用于把当前设备上的一个文件或目录推送到同一局域网内的另一台已配对设备。

更多排障条目见：[常见问题](faq.md)。

## 核心能力

- 支持单文件复制。
- 支持目录复制，目录语义接近 `cp -r`。
- 支持 Windows、macOS、Linux，以及嵌入式 Linux/BusyBox/OpenWrt 类环境。
- 接收端以用户态 daemon 运行，不需要 root 或管理员权限。
- 支持后台 daemon 模式，适合没有 systemd、Avahi、服务注册能力的嵌入式设备。
- 支持首次短码配对；配对后传输使用 TLS 1.3 和设备公钥 pinning。
- 局域网发现使用内置 UDP multicast；如果发现不可用，可以使用静态 `host:port` 地址。

## 构建

在当前平台构建：

```sh
GOCACHE=/tmp/net-copy-go-build go build -buildvcs=false -o ncp ./cmd/ncp
```

说明：

- 当前目录不是有效 Git 仓库时，需要加 `-buildvcs=false`。
- 如果用户 home 下的 Go build cache 不可写，可以像上面一样把 `GOCACHE` 指到 `/tmp`。

## 快速开始

假设有两台设备：

- 设备 A：发送文件。
- 设备 B：接收文件。

在设备 B 上启动接收端 daemon：

```sh
ncp daemon start --background
```

生成一次性配对码：

```sh
ncp pair-code
```

输出示例：

```text
Pairing code: XXXX-XXXX-XXXX
Expires: 2026-05-22T23:59:00+08:00
```

在设备 A 上配对设备 B：

```sh
ncp pair <设备B名称或host:port> --code XXXX-XXXX-XXXX --as b
```

复制文件到设备 B：

```sh
ncp ./file.txt b:~/file.txt
```

复制目录到设备 B：

```sh
ncp ./mydir b:~/backup
```

如果目标已存在，默认失败。显式覆盖普通文件：

```sh
ncp ./file.txt b:~/file.txt --force
```

## 常用命令

查看帮助：

```sh
ncp --help
```

启动 daemon：

```sh
ncp daemon start --background
```

前台运行 daemon，适合 supervisor、init 脚本或调试：

```sh
ncp daemon run
```

查看 daemon 状态：

```sh
ncp daemon status
```

停止 daemon：

```sh
ncp daemon stop
```

生成配对码：

```sh
ncp pair-code
```

配对设备：

```sh
ncp pair <device-or-host:port> --code <code> --as <alias>
```

查看设备：

```sh
ncp devices
```

诊断目标设备连通性：

```sh
ncp diag <device-or-host:port>
```

`diag` 会检查 DNS 解析、TCP 连接、TLS/HTTP `/v1/info`，适合排查配对前的网络问题。

添加静态地址提示：

```sh
ncp devices add <alias> <host:port>
```

注意：静态地址提示只解决“找不到设备地址”的问题，不能跳过配对。复制前仍然需要执行 `ncp pair`。

取消配对：

```sh
ncp unpair <alias>
```

查看配置：

```sh
ncp config get name
ncp config get listen
ncp config get receive-dir
ncp config get device-id
```

修改配置：

```sh
ncp config set name my-device
ncp config set listen :57291
ncp config set receive-dir ~/Downloads/net-copy
```

## 路径语义

复制命令格式：

```sh
ncp <src> <device>:<remote-path> [--force]
```

示例：

```sh
ncp ./a.txt laptop:~/a.txt
ncp ./a.txt laptop:Downloads/a.txt
ncp ./a.txt win:C:/Users/me/Desktop/a.txt
```

远端路径规则：

- `~` 在接收端展开为接收端当前用户的 home。
- 相对路径会解析到接收端配置的 `receive-dir` 下。
- 绝对路径按接收端操作系统解析。
- Windows 远端路径建议使用正斜杠，例如 `win:C:/Users/me/a.txt`。

目录复制规则：

- 如果远端目标不存在，目标路径会作为新目录创建。
- 如果远端目标已存在且是目录，会把源目录复制为该目录下的子目录。
- 如果目标存在且不加 `--force`，默认失败。

## 嵌入式设备

嵌入式 Linux、BusyBox、OpenWrt 等环境通常没有 systemd user、Avahi 或桌面自启动能力。推荐使用：

```sh
ncp daemon start --background
```

也可以用前台模式交给设备自己的 init、supervisor 或启动脚本管理：

```sh
ncp daemon run
```

如果 UDP multicast 发现不可用，可以直接使用 IP 和端口配对：

```sh
ncp pair 192.0.2.20:57291 --code <code> --as router
```

或者先添加静态地址提示：

```sh
ncp devices add router 192.0.2.20:57291
ncp pair router --code <code>
```

## 安全模型

- 每台设备第一次运行时会生成稳定的设备 ID 和 Ed25519 设备密钥。
- `ncp pair-code` 会打开一个短时间、一次性的配对窗口。
- 配对成功后，双方保存对方设备公钥。
- 后续传输使用 TLS 1.3。
- 发送端会校验接收端证书中的公钥是否等于配对时保存的公钥。
- 接收端会校验复制请求上的发送端签名。

## 配对排障

如果执行：

```sh
ncp pair win-host:57291 --code <code> --as W
```

看到类似：

```text
dial tcp 127.0.1.1:57291: connect: connection refused
```

说明 `win-host` 这个名字被解析到了本机回环地址，不是目标 Windows 设备。请改用目标设备的局域网 IP：

```sh
ncp pair 192.168.x.x:57291 --code <code> --as W
```

如果看到：

```text
context deadline exceeded
```

通常表示 TCP 连接超时，常见原因：

- 目标设备上的 `ncp daemon` 没有运行。
- 目标 daemon 只监听了 `127.0.0.1:57291`，没有监听局域网地址或 `:57291`。
- 目标设备 IP 不对。
- Windows 防火墙拦截了 TCP 57291。
- 两台设备不在同一个可达网络内，例如 WSL、虚拟网卡、VPN、NAT 隔离。

在发送端先运行：

```sh
ncp diag 192.168.x.x:57291
```

在接收端确认监听地址：

```sh
ncp config get listen
ncp daemon status
```

推荐接收端监听：

```sh
ncp config set listen :57291
ncp daemon stop
ncp daemon start --background
```

Windows 接收端还需要允许防火墙入站 TCP 57291。

## 当前限制

- 只支持从当前设备推送到远端设备，不支持从远端拉取。
- 一次命令只支持一个源路径。
- 不支持断点续传。
- 不复制 symlink、FIFO、device file 等特殊文件。
- 元数据只尽量保留内容、mtime 和权限位，不保留 ACL、owner、xattr。
- Linux 自启动优先支持 systemd user；没有 systemd user 的环境请使用 `daemon start --background` 或设备自己的启动脚本。
