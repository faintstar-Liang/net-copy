# 常见问题

这份 FAQ 汇总当前开发和联调过程中已经遇到的问题，以及对应的判断方法和处理步骤。

## 当前 `ncp` 是跨平台二进制吗？

不是。`ncp` 是针对构建机当前系统生成的单个平台二进制。

例如在 Linux x86_64 上构建出的 `ncp` 是 Linux ELF，只能直接运行在兼容的 Linux x86_64 环境。Windows、macOS、ARM Linux、OpenWrt 等平台需要分别交叉编译。

查看当前二进制平台：

```sh
file ncp
```

跨平台构建命令见：[跨平台编译指南](cross-build.md)。

## Go 构建报 `error obtaining VCS status`

现象：

```text
error obtaining VCS status: exit status 128
Use -buildvcs=false to disable VCS stamping.
```

原因：当前目录里有 `.git` 占位，但不是有效 Git 仓库，Go 构建时读取 VCS 信息失败。

处理：

```sh
go build -buildvcs=false -o ncp ./cmd/ncp
```

或者把项目初始化为正常 Git 仓库。

## Go 测试报 build cache 只读

现象：

```text
failed to initialize build cache at /home/.../.cache/go-build: read-only file system
```

原因：当前环境的 home 缓存目录不可写。

处理：把 `GOCACHE` 指到可写目录，例如 `/tmp`：

```sh
GOCACHE=/tmp/net-copy-go-build go test -buildvcs=false ./...
GOCACHE=/tmp/net-copy-go-build go build -buildvcs=false -o ncp ./cmd/ncp
```

## 主机名被解析到 `127.0.1.1`

现象：

```text
ncp: Post "https://win-host:57291/v1/pair": dial tcp 127.0.1.1:57291: connect: connection refused
```

原因：`win-host` 这个名字在发送端被解析成本机回环地址，不是目标 Windows 设备。

处理：

- 不要用这个主机名配对。
- 改用目标设备的局域网 IP 或 WSL mirrored 场景下的 `127.0.0.1`。
- 先用 `diag` 确认：

```sh
ncp diag <host-or-ip>:57291
```

## 配对时报 `context deadline exceeded`

现象：

```text
ncp: Post "https://192.168.x.x:57291/v1/pair": context deadline exceeded
```

原因：发送端没有在超时时间内连上目标 daemon。常见原因：

- 目标设备上的 `ncp daemon` 没有运行。
- 目标 daemon 只监听了 `127.0.0.1:57291`，没有监听局域网地址或 `:57291`。
- IP 地址不对。
- Windows 防火墙拦截 TCP 57291。
- WSL、VPN、虚拟网卡或 NAT 隔离导致网络不可达。

处理：

在发送端执行：

```sh
ncp diag <target>:57291
```

在接收端确认 daemon：

```sh
ncp config get listen
ncp daemon status
```

推荐监听配置：

```sh
ncp config set listen :57291
ncp daemon stop
ncp daemon start --background
```

调试时可以前台运行：

```sh
ncp daemon run
```

## WSL 开启 mirrored networking 后应该连哪个地址？

WSL mirrored networking 会影响 Windows 主机和 WSL 之间的访问方式。

在 mirrored 模式下，如果 Windows 端运行 `ncp daemon`，WSL 里访问 Windows 端服务应优先使用：

```sh
ncp diag 127.0.0.1:57291
ncp pair 127.0.0.1:57291 --code <code> --as W
```

不要优先使用 NAT 模式常见的网关地址。在 mirrored 模式下这类网关地址经常不是正确入口。

Windows 端验证：

```powershell
.\ncp-windows-amd64.exe config set listen :57291
.\ncp-windows-amd64.exe daemon run
```

另开 PowerShell：

```powershell
Test-NetConnection 127.0.0.1 -Port 57291
curl.exe -k https://127.0.0.1:57291/v1/info
```

WSL 端验证：

```sh
./ncp diag 127.0.0.1:57291
```

如果 Windows 本机验证成功，但 WSL 仍连不上，重启 WSL：

```powershell
wsl --shutdown
```

然后重新打开 WSL。

## Windows 防火墙已经放开但仍然超时

先区分是 Windows 本机都连不上，还是只有其他设备/WSL 连不上。

Windows 本机测试：

```powershell
Test-NetConnection 127.0.0.1 -Port 57291
curl.exe -k https://127.0.0.1:57291/v1/info
```

如果 Windows 本机失败：

- daemon 没运行。
- daemon 监听端口不是 57291。
- 端口被其他程序占用。

如果 Windows 本机成功，但其他设备失败：

- 检查 Windows 防火墙入站规则是否允许 TCP 57291。
- 检查网络配置文件是专用网络还是公用网络。
- 检查监听地址是否是 `:57291`，而不是 `127.0.0.1:57291`。
- 如果发送端是 WSL mirrored，优先用 `127.0.0.1:57291`。

## 如何确认 daemon 是否监听在正确地址？

接收端查看配置：

```sh
ncp config get listen
```

推荐输出：

```text
:57291
```

前台启动 daemon：

```sh
ncp daemon run
```

正常会看到：

```text
ncp daemon listening on <ip>:57291
```

如果你看到的是 `127.0.0.1:57291`，则只允许本机连接。需要改为：

```sh
ncp config set listen :57291
```

然后重启 daemon。

## `ncp diag` 各阶段如何解读？

示例：

```text
target: 127.0.0.1:57291
dns: 127.0.0.1 -> 127.0.0.1
tcp: ok
tls/http: ok
device: name=win-host id=... fingerprint=... cert=ed25519
```

含义：

- `dns`：主机名解析结果。
- `tcp`：TCP 端口是否可达。
- `tls/http`：是否是可用的 `ncp daemon` HTTPS 服务。
- `device`：远端 daemon 返回的设备信息。

如果 `dns` 解析到 `127.x.x.x`，但你本来要连接另一台设备，说明主机名解析错了。

如果 `tcp` 失败，先查 daemon 是否运行、监听地址、防火墙、目标 IP。

如果 `tcp` 成功但 `tls/http` 失败，端口上可能不是新版 `ncp daemon`，或者目标运行的是旧版本/非 TLS 服务。

## `ncp pair-code` 生成了配对码，但配对仍失败

先判断失败发生在哪一步：

- 连接失败：看 `diag`，属于网络/监听/防火墙问题。
- 返回 `pairing code expired`：配对码过期，重新生成。
- 返回 `invalid pairing code`：配对码输入错误，注意大小写、连字符和过期时间。
- 返回 `pairing is not open`：接收端 daemon 没读到配对窗口，重新执行 `pair-code`，必要时重启 daemon。

推荐流程：

接收端：

```sh
ncp daemon run
ncp pair-code
```

发送端：

```sh
ncp diag <target>:57291
ncp pair <target>:57291 --code <code> --as <alias>
```

## 静态地址提示能不能跳过配对？

不能。

```sh
ncp devices add router 192.0.2.20:57291
```

这只是在本地保存一个地址提示，解决自动发现不可用的问题。复制前仍然必须完成配对：

```sh
ncp pair router --code <code>
```

## Windows 目标路径怎么写？

远端路径按接收端操作系统解析。Windows 建议使用正斜杠：

```sh
ncp ./a.txt W:C:/Users/me/Desktop/a.txt
```

因为 `device:path` 会按第一个冒号拆分，所以 `W:C:/...` 中的 `C:` 会保留给远端路径。

## 复制目录时目标路径为什么和 `cp -r` 类似？

当前目录语义：

- 目标不存在：目标路径作为新目录创建。
- 目标已存在且是目录：源目录会复制到目标目录下，成为子目录。
- 目标存在且不加 `--force`：默认失败，避免误覆盖。

## 为什么不复制 symlink、FIFO、device file？

当前版本只支持普通文件和目录。特殊文件跨平台语义差异大，且可能带来安全问题，所以第一版直接拒绝。

## 嵌入式设备没有 systemd 怎么办？

使用内置后台 daemon：

```sh
ncp daemon start --background
```

或者前台运行交给设备自己的 init/supervisor：

```sh
ncp daemon run
```

自动发现不可用时，直接用 IP 配对：

```sh
ncp pair 192.0.2.20:57291 --code <code> --as router
```

## 什么时候需要重新构建 Windows 端二进制？

只要 CLI、daemon、协议、配对或诊断逻辑有更新，就需要重新构建并替换 Windows 端二进制：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-windows-amd64.exe ./cmd/ncp
```

否则 Windows 端可能还在运行旧协议或没有新命令。
