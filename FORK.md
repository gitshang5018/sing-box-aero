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

- XHTTP 传输已加（见下节）；tsubasa 补丁再加后定最终版本号。
- NekoBox 集成阶段：libcore 本体编译、golden 配置测试、与 libcore
  go.mod 的共享模块版本对齐（`check_versions`）在那时做，本基线未验。
- AeroWrt 集成阶段：路由器标签构建已在本基线验证（linux/amd64、arm64），
  真机运行未验。

## XHTTP 客户端传输（2027-01-01 移植）

- 来源：Leadaxe/sing-box-lx commit `687f8e9bd88ef5414eea13425ece58f7b55fc4dd`
  （基于 sing-box 1.14.12 线），Discli 于 2027-01-01 同意引入。
  许可证 GPL-3.0-or-later + 与上游相同的附加条款（不得用 sing-box 名称
  或暗示关联），与本 fork 现行许可证一致，署名保留在
  `transport/v2rayxhttp/client.go` 包注释与本节。
- 拷入：`transport/v2rayxhttp/`（客户端实现 + lx 测试）、
  `option/v2ray_xhttp.go`、`option/v2ray_xhttp_xmux_range.go`（+测试）、
  `common/tls/std_config_quic.go`、`common/tls/utls_client_std.go`
  （HTTP/3 需要的 STDConfigForQUIC 与 uTLS→crypto/tls 转换）。
- 接入面（本 fork 自写，约 11 行）：`constant/v2ray.go` 加
  `V2RayTransportTypeXHTTP = "xhttp"`；`option/v2ray_transport.go` 加
  `XHTTPOptions` 字段与 marshal/unmarshal/schema 三处 case；
  `transport/v2ray/transport.go` 的 `NewClientTransport` 加一个 case 直调
  `v2rayxhttp.NewClient`。lx 原版用 `with_xhttp` 标签 + 注册表门控，
  本 fork 无条件注册（路由器/Android 现有标签直接可用），HTTP/3 部分
  仍随 `with_quic`。服务端未移植：inbound 用 xhttp 会报
  `unknown transport type: xhttp`。
- 剥离的四个 lx 内部包引用：
  - `common/lxtrace`（连接测试追踪）：删 `conntest_lx.go` 及其测试，
    `trace_stub.go` 提供同名 no-op，拨号路径等同 lx 无追踪时行为。
  - `common/lxsniffguard`（SNI 防护）：删 `sniff_guard_lx.go` 及其测试，
    client/http3 里直通原 dialer，不做 decoy/重试。
  - `common/lxdatagram`（QUIC 握手伪装）：http3 直接用 packetConn 拨号。
  - `common/badh2`（http2.StreamError 隐藏）：逻辑内联为
    `transport/v2rayxhttp/stream_error.go`，功能保留。
  另：lx 的 `adapter.OutboundTagFromContext` 本 fork 没有，值域上限警告
  不带 outbound tag 前缀；`verifyConnection` 按 lx 原义补在
  `utls_client_std.go`。
- 字段（`transport: {"type":"xhttp", ...}`，与 Xray 对齐）：
  `host`、`path`、`mode`（auto|packet-up|stream-up|stream-one；auto 时
  Reality→stream-one、否则 packet-up）、`headers`、`x_padding_bytes`、
  `xmux`（max_concurrency/max_connections/c_max_reuse_times/
  h_max_request_times/h_max_reusable_secs/h_keep_alive_period，区间接受
  "min-max"、单数、[min,max] 三种写法）、`no_grpc_header`、
  session/seq placement 与 key、`session_table`/`session_length`、
  uplink data placement/key/chunk size/method、x_padding obfs 五字段、
  `sc_max_each_post_bytes`、`sc_min_posts_interval_ms`；
  `sc_max_concurrent_posts` 与四个 server-only 字段接受但忽略。
  HTTP 版本按 Xray 规则：Reality 恒 h2；无 TLS 用 http/1.1；
  `tls.alpn` 单独 ["http/1.1"]→1.1、["h3"]→HTTP/3，其余（含双
  ["h2","http/1.1"]）→h2 且 ALPN 原样保留。
- AeroWrt 节点模型映射：`network:"xhttp"`→`transport.type`，
  `path`→`transport.path`，`host`→`transport.host`，`mode`→
  `transport.mode`，`alpn`→`tls.alpn`，`sni`→`tls.server_name`，
  `fingerprint`→`tls.utls.fingerprint`，`security:"reality"`+
  `public_key`→`tls.reality`，`uuid`/`flow`/`server`/`port` 同名。
  AeroWrt 现模型没有 xmux/placement/padding 等字段，生成配置时不写即
  用 Xray 兼容默认值；要暴露这些字段需先扩节点模型。
- 验证（2027-01-01，本地 VM）：路由器标签
  `with_acme,with_clash_api,with_dhcp,with_gvisor,with_quic,
  with_tailscale,with_utls,with_wireguard` linux/amd64+arm64 构建通过，
  amd64 体积较基线 +176,128 字节；lx XHTTP 测试 145 个顶层用例通过，
  5 个 HTTP/3 往返用例因 VM 禁 UDP（sendmsg operation not permitted）
  失败、非代码问题；真实节点（路由器 store.json）CDN TLS auto
  （packet-up）、Reality auto（stream-one）、Reality 服务端 stream-up
  均实测通，出口 IP 与路由器 xray sidecar 同节点一致。CDN 节点
  stream-up/stream-one 超时（服务端/CDN 只走 packet-up）；store 里
  没有 TLS stream-up 节点，该组合真实节点未验；HTTP/3 真实节点未验
  （VM 无 UDP）；路由器真机未验。
