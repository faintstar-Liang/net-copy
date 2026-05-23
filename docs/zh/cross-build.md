# 跨平台编译指南

当前目录下的 `ncp` 二进制不是跨平台通用产物。它是针对构建机平台生成的单个平台二进制。

例如，在 Linux x86_64 上运行：

```sh
GOCACHE=/tmp/net-copy-go-build go build -buildvcs=false -o ncp ./cmd/ncp
```

得到的是 Linux x86_64 ELF 可执行文件，只能直接运行在兼容的 Linux x86_64 环境中。

Go 源码可以交叉编译。不同平台需要分别产出不同二进制。

## 通用说明

推荐构建参数：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build -buildvcs=false -trimpath -o <output> ./cmd/ncp
```

参数说明：

- `CGO_ENABLED=0`：生成更容易分发的纯 Go 二进制。
- `GOOS`：目标操作系统，例如 `linux`、`windows`、`darwin`。
- `GOARCH`：目标 CPU 架构，例如 `amd64`、`arm64`、`arm`。
- `-buildvcs=false`：当前目录不是有效 Git 仓库时必须加。
- `-trimpath`：去掉构建机路径信息，便于分发。

## 常见平台

Linux x86_64：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-linux-amd64 ./cmd/ncp
```

Linux ARM64：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -trimpath -o dist/ncp-linux-arm64 ./cmd/ncp
```

Linux ARMv7，常见于部分嵌入式设备：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -buildvcs=false -trimpath -o dist/ncp-linux-armv7 ./cmd/ncp
```

Linux ARMv6，常见于较老设备：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 go build -buildvcs=false -trimpath -o dist/ncp-linux-armv6 ./cmd/ncp
```

Windows x86_64：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-windows-amd64.exe ./cmd/ncp
```

Windows ARM64：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -buildvcs=false -trimpath -o dist/ncp-windows-arm64.exe ./cmd/ncp
```

macOS Intel：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-darwin-amd64 ./cmd/ncp
```

macOS Apple Silicon：

```sh
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -buildvcs=false -trimpath -o dist/ncp-darwin-arm64 ./cmd/ncp
```

OpenWrt 常见目标需要根据设备 CPU 选择：

```sh
# ARM64
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -trimpath -o dist/ncp-openwrt-arm64 ./cmd/ncp

# MIPS little-endian soft-float，部分老路由器可能需要
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -buildvcs=false -trimpath -o dist/ncp-openwrt-mipsle ./cmd/ncp

# MIPS big-endian soft-float
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=mips GOMIPS=softfloat go build -buildvcs=false -trimpath -o dist/ncp-openwrt-mips ./cmd/ncp
```

## 一次性构建多个平台

可以手动执行：

```sh
mkdir -p dist

GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-linux-amd64 ./cmd/ncp
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -trimpath -o dist/ncp-linux-arm64 ./cmd/ncp
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -buildvcs=false -trimpath -o dist/ncp-linux-armv7 ./cmd/ncp
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-windows-amd64.exe ./cmd/ncp
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -buildvcs=false -trimpath -o dist/ncp-darwin-amd64 ./cmd/ncp
GOCACHE=/tmp/net-copy-go-build CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -buildvcs=false -trimpath -o dist/ncp-darwin-arm64 ./cmd/ncp
```

## 验证产物

在 Linux 上可以用 `file` 查看目标格式：

```sh
file dist/ncp-linux-amd64
file dist/ncp-windows-amd64.exe
file dist/ncp-darwin-arm64
```

Linux 目标可以直接运行：

```sh
./dist/ncp-linux-amd64 --help
```

Windows 和 macOS 目标需要放到对应系统上运行验证。

## 分发建议

- 每个平台单独发布一个文件。
- Windows 产物使用 `.exe` 后缀。
- 嵌入式 Linux 优先使用 `CGO_ENABLED=0` 的静态纯 Go 构建。
- 如果目标设备 CPU 不确定，先在设备上查看：

```sh
uname -m
```

常见对应关系：

- `x86_64`：`GOARCH=amd64`
- `aarch64`：`GOARCH=arm64`
- `armv7l`：`GOARCH=arm GOARM=7`
- `armv6l`：`GOARCH=arm GOARM=6`
- `mips`：`GOARCH=mips`
- `mipsel`：`GOARCH=mipsle`
