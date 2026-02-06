# KnooexBot_go

Go 版本的 Konnex 自动化脚本（多账号 + 可选代理 + 签到 + Testnet 任务）。

- 维护者：`hahaha1112`
- 仓库：`https://github.com/hahaha1112/KnooexBot_go`

## 功能

- 多账号批量运行（从 `accounts.txt` 读取）
- 可选代理（从 `proxy.txt` 读取），支持代理轮换
- EVM 钱包签名登录
- 查询积分（Balance）
- 签到（Check-In）
- Testnet：获取任务、提交任务、轮询状态、提交反馈

## 环境要求

- Go 1.22+

## 配置

### 1) 账号文件 `accounts.txt`

在仓库根目录创建/编辑 `accounts.txt`，每行一个 EVM 私钥：

```
0xabc...
0xdef...
```

模板：`accounts.example.txt`（本仓库不会提交你的 `accounts.txt`）。

### 2) 代理文件 `proxy.txt`（可选）

在仓库根目录创建/编辑 `proxy.txt`，每行一个代理，例如：

```
127.0.0.1:7897
http://127.0.0.1:7897
https://127.0.0.1:7897
socks5://127.0.0.1:7897
http://user:pass@127.0.0.1:7897
```

模板：`proxy.example.txt`（本仓库不会提交你的 `proxy.txt`）。

## 运行

在仓库根目录：

```powershell
go run ./cmd/konnexbot -once
```

不加参数会交互提示是否使用代理/是否轮换。

### 常用参数

- `-accounts`：指定 `accounts.txt` 路径
- `-proxies`：指定 `proxy.txt` 路径
- `-use-proxy`：启用代理（不提示交互）
- `-rotate-proxy`：代理失效时自动轮换（不提示交互）
- `-once`：只跑一轮后退出（不进入 24 小时循环）

示例：

```powershell
go run ./cmd/konnexbot -once -use-proxy -rotate-proxy
```

## 常见问题

### Windows：C 盘空间不足导致 Go 编译失败

如果出现写入 `C:\Windows\TEMP` / Go 缓存失败（例如 “There is not enough space on the disk.”），把 Go 的临时目录/缓存挪到项目目录：

```powershell
$env:CGO_ENABLED="0"
$env:GOTMPDIR="$pwd\\.gotmp"
$env:GOCACHE="$pwd\\.gocache"
$env:GOMODCACHE="$pwd\\.gomodcache"
$env:TEMP=$env:GOTMPDIR; $env:TMP=$env:GOTMPDIR
mkdir $env:GOTMPDIR,$env:GOCACHE,$env:GOMODCACHE -Force | Out-Null
go run ./cmd/konnexbot -once
```

## 安全提示

- `accounts.txt` 包含私钥，请勿上传到 GitHub/网盘/群聊。
- 建议仅使用新钱包或小额钱包进行测试。

