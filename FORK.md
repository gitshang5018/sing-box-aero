# sing-box fork（双端共用）

这是 AeroWrt（路由器）与 NekoBox（Android）共用的 sing-box fork 基线。
本文件记录基线、补丁来源与移植适配；neko 补丁集的逐项说明见 [NEKO.md](NEKO.md)。

## 上游基线

- 上游：SagerNet/sing-box **v1.14.13**，commit `e154af2`（Bump version）。
- 当前 fork 版本：`1.14.13-neko-1`（`constant/version.go`）。
  这是基线步骤的临时版本号：后续 XHTTP / tsubasa 补丁加完后再定最终版本号，
  届时同步改 `constant/version.go` 与本文件。

## neko 补丁来源与清单

- 来源工件：NekoBox 仓库 `libcore/patches/sing-box-v1.14.8-neko-1.diff`
  （34 文件），即 NEKO.md 记录的 `1.14.8-neko-1` 补丁集，2027-01-01 用
  `patch -p1 -N --batch` 应用到 v1.14.13。
- 补丁清单（逐项理由、证据、升级复核点见 NEKO.md 的两张表）：
  - `boxapi/`（v2ray stats API）与 `nekoutils/`（geoip/geosite 路径、selector 回调）
  - dialer `DoNotSelectInterface` 及全部接口选择入口的守卫
  - vless mux 时禁用 flow；box.go `needCacheFile` / traffic manager 条件
  - DNS rule action `fallback`（含 legacy 模式）；legacy 模式 fakeip 只接 A/AAAA
  - SOCKS5 UDP ASSOCIATE 声明未指定源地址；SOCKS/HTTP 握手期限
  - selector `SelectOutbound` 串行化
  - WireGuard：启动报错不带密钥材料；`StdNetBind` 只用于固定 `listen_port`；
    `ClientBind` Send 不等待、Open 与 connect 共用 `connAccess`（Cookie 回复竞态）
  - NetworkManager `NoDefaultInterface` 守卫（平台监视器从不报告默认接口时
    不暂停网络、不记错误）
  - 各补丁的 fork 回归测试（`*_neko_test.go`、`dns/router_fallback_test.go`）

## 本次移植的适配点（1.14.8 → 1.14.13）

应用结果：源码只有一个 reject（`route/network.go`）；`box.go`、`dns/router.go`
只有 offset；`transport/wireguard/endpoint.go` 三个 hunk fuzz 2，逐个读过无误。
`go.mod`（2/4 hunk 失败）与 `go.sum`（5/8 hunk 失败）按预期丢弃后重新推导（见下）。

1. **`route/network.go` 手工适配**：上游把默认接口读取收敛到
   `currentDefaultInterface()`，并在 PostStart 新增一处
   `defaultInterface == nil` → `NetworkPause` + `missing default interface`
   日志（原补丁只守 `dispatchInterfaceUpdateLocked` 一处）。
   守卫抽成 `noDefaultInterface()` 辅助函数，两处都加，保持原语义：
   只对非 bindInterface 模式、监视器实现 `NoDefaultInterface() bool` 且为
   true 时静默跳过；bindInterface 模式绑定接口缺失仍暂停并报错。
   PostStart 跳过时 `initialInterface` 保持 nil、`networkResetPending`
   保持 false，Started 阶段不会因此派发接口更新。
   新增 `route/network_neko_test.go` 钉住两处守卫与 bindInterface 对照组
   （libcore 的 `TestBoxInstanceStartDoesNotReportMissingDefaultInterface`
   在 NekoBox 仓，不在本仓）。
2. **WireGuard 测试签名**：上游 `Endpoint.Start(false)` 改为 `Start()`，
   `transport/wireguard/bind_neko_test.go` 与 `endpoint_neko_test.go`
   各一处跟改。
3. **版本号**：`constant/version.go` 改为 `1.14.13-neko-1`（见上，最终版待定）。
4. **`go.mod` / `go.sum` 重新推导**：按 NEKO.md 的 go.mod 节流程——上游
   go.mod 起步，`go` 指令抬到 `1.26.12`，非 `github.com/sagernet/*`、
   非 anthropic-sdk 的依赖 `go get` 最新，再 `go mod tidy`。结果：
   70 个模块版本抬升，新增 `github.com/kamstrup/intmap`、
   `github.com/pion/transport/v5`，tidy 丢弃 `github.com/google/gopacket`、
   `github.com/pion/transport/v4`、`golang.org/x/tools`；
   sagernet 模块全部保持上游 v1.14.13 钉的版本；
   anthropic-sdk 上游 v1.14.13 已不再 require，无需保留。
   安全下限均已超过：`golang.org/x/net` v0.65.0、`golang.org/x/crypto`
   v0.62.0、`github.com/andybalholm/brotli` v1.3.0、
   `github.com/klauspost/compress` v1.21.0。

## 许可证

上游 sing-box 为 GPL-3.0-or-later，另有附加条款（见 [LICENSE](LICENSE)）：
未经事先同意，衍生版不得使用 sing-box 名称或暗示与上游有关联。
本 fork 的分发（路由器固件、Android 应用）须遵守 GPL-3.0 与该附加条款，
对外名称与宣传不得暗示上游背书。

## 后续计划

- XHTTP 传输与 tsubasa 补丁在本基线之上再加，加完定最终版本号。
- NekoBox 集成阶段：libcore 本体编译、golden 配置测试、与 libcore
  go.mod 的共享模块版本对齐（`check_versions`）在那时做，本基线未验。
- AeroWrt 集成阶段：路由器标签构建已在本基线验证（linux/amd64、arm64），
  真机运行未验。
