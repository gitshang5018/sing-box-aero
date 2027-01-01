# sing-box fork（双端共用）

这是 AeroWrt（路由器）与 NekoBox（Android）共用的 sing-box fork 基线。
本文件记录基线、补丁来源与移植适配；neko 补丁集的逐项说明见 [NEKO.md](NEKO.md)。

## 上游基线

- 上游：SagerNet/sing-box **v1.14.13**，commit `e154af2`（Bump version）。
- 当前 fork 版本：`1.14.13-aero-2`（`constant/version.go`，2027-01-01
  XHTTP + tsubasa 加完后定版 aero-1，基线步骤时曾为 `1.14.13-neko-1`；
  aero-2 把 tsubasa stream reset 归类为 ECONNRESET，与 TCP RST 同级，
  不再每条拨号失败连接刷一条 ERROR）。
  Release 标签 `v1.14.13-aero-2`，CI `.github/workflows/build-aero.yml`
  产出 linux amd64/arm64/armv7/mipsle 内核包（路由器标签 +
  `with_tsubasa`，tsubasa 副本打 faketcp Control 补丁后以
  `-modfile` + replace 构建）与 `sha256sums.txt`。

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

- XHTTP、tsubasa 均已加（见下两节），版本号已定 `1.14.13-aero-1`。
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

## tsubasa outbound（2027-01-01）

- 来源：`github.com/AFK-in-RL/tsubasa v1.314.3` 公开包 `relay` /
  `subscribe` / `crypto`，普通模块依赖引入（无 replace、无 vendoring）。
  Discli 于 2027-01-01 批准方案 A：fork `go` 指令抬到 **1.27.5**
  （tsubasa v1.314.3 的 go.mod 要求），官方工具链 sha256 校验后构建。
  依赖连带抬升：`github.com/sagernet/gvisor` mod.1 → mod.3
  （tsubasa 要求），其余共享模块版本与 fork 原有版本一致；
  `go mod tidy` 已完整跑通。
- 许可证：tsubasa 为 **PolyForm Noncommercial License 1.0.0**，原文在
  `protocol/tsubasa/LICENSE`，Required Notice 在
  `protocol/tsubasa/NOTICE`，汇总见根目录 `THIRD_PARTY`。
  **含 `with_tsubasa` 的构建只限非商用**（个人使用/研究/实验/爱好），
  不得商用或商业分发；分发副本须带许可证条款（或 URL）与
  Required Notice。fork 本体其余部分仍为 GPL-3.0-or-later + 附加条款。
- 接入面：build tag `with_tsubasa` 门控（`include/tsubasa.go` /
  `include/tsubasa_stub.go`）；无 tag 时配置里用 `type:"tsubasa"`
  明确报错要求 `-tags with_tsubasa`，不静默降级。
  实现在 `protocol/tsubasa/`（outbound.go / udp.go / options.go），
  选项结构 `option/tsubasa.go`，类型常量 `constant/proxy.go`。
- 字段（与 tsubasa 分享链接对齐）：`server`、`server_port`、
  `password`、`transport`（udp|faketcp|faketcp-auto，空默认 udp，
  legacy tcp 明确拒绝）、`obfs`、`look`、`sni`、`hello`（空|browser）、
  `ip`（内层网段字符串）、`also`（地址列表）、`ports`（端口列表）、
  `via`（链密码，server 为第一跳）。组合校验复用上游
  `subscribe.ParseURI`（also/ports 与 via 互斥、look 与 obfs 组合等），
  错误不引用密码。`detour` 不支持、明确报错：wire 直拨，防回环靠
  dialer 字段（bind_interface / routing_mark /
  auto_detect_interface）；`netns` 同样明确报错。
- 行为：TCP 走 `relay.Client.OpenStream`（域名原样交给服务端解析），
  UDP 走 `OpenUDP` datagram flow，`ListenPacket` 按目标 demux
  （每目标一条 flow）；FEC 开（Enabled+HARQ），MaxWire 1452、
  keepalive 15s、Calibrate/DiscoverMTU/Reorder 开，与上游 tun
  客户端默认一致。应用侧 PacketIO 为 sink：本 outbound 只承载
  streams/datagram，不接管内层 IP 包（服务端送入的包丢弃并记一次
  Debug）。拨号等会话建立上限 30s，超时报错说明服务器不可达或
  密码/transport 不匹配。域名 server 用 sing-box DNS 解析。
- 防回环：`relay.Config.Control` 接 DefaultDialer 的
  `UDPListenerControl()`，UDP wire 带 SO_MARK / 绑接口等标记。
  fake-TCP wire 上游不经 Control：补丁记录在
  `protocol/tsubasa/patches/0001-faketcp-control.patch`（scratch
  副本上 linux/windows/darwin/android 构建验证），但**不随模块依赖
  自动生效**，AeroWrt 构建须 `-overlay` 替换 7 个文件或 replace
  打过补丁的副本，见该目录 README。不打补丁的兜底是 AeroWrt
  直连清单列 tsubasa 服务器 IP 及 also 地址。
- Android：无 CAP_NET_RAW，`faketcp-auto` 降级 udp 并打 Warn
  （look=tls 同步改 quic），显式 `faketcp` 直接报错说明原因。
- 验证（2027-01-01，本地 VM，Go 1.27.5）：路由器标签
  `with_acme,with_clash_api,with_dhcp,with_gvisor,with_quic,
  with_tailscale,with_utls,with_wireguard` linux/amd64 无 tsubasa
  构建通过；加 `with_tsubasa` 后 linux/amd64、linux/arm64 构建
  通过，Android arm64 `include`+`protocol/tsubasa` 包构建通过
  （NekoBox libcore/gomobile 集成不在本仓验）。`go vet` 与
  `protocol/tsubasa` 单元测试（字段校验、Android 降级、detour
  报错、坏字段表）通过。XHTTP 回归：`option` 通过，
  `transport/v2rayxhttp` 除 5 个 HTTP/3 用例外通过，该 5 个为 VM
  禁 UDP 所致、与阶段 1 记录一致。三台 VPS 节点配置
  `sing-box check` 均通过。本地端到端（自建 relay 服务端
  streams+obfs=tls+FEC，socks 入站 + tsubasa outbound）：
  会话建立 streams/datagrams 均可用，TCP stream 本地 HTTP 200、
  Google 204 通，UDP flow 打开且回声 datagram 到达 demux
  （socks UDP 回复最后一跳被 VM 禁未连接 UDP sendto 拦下）。
- 未验证：三台 VPS 真实节点实测（VM 出站 UDP 只通 8.8.8.8:53、
  raw socket 无 CAP_NET_RAW、SSH 密钥未授权，无法从 VM 直连
  15300；204/出口/hark/UDP DNS/10MB 与 yamabiko sidecar 对比
  待路由器或 VPS 视角补测）；路由器真机、Android 真机/libcore、
  faketcp 真机、via/also/ports/look 等字段组合的真实节点行为。

## 路由器真实节点实测（2027-01-01，aarch64，独立 socks 入站）

fork arm64 二进制（路由器标签 + `with_tsubasa`，tsubasa 已打
faketcp Control 补丁，strip 后约 59MB）传路由器 `/tmp` 独立运行，
不替换现行 sing-box。curl `--socks5-hostname` 且清掉代理环境变量，
先验出口再测速：

- tsubasa HK2：出口原生 HK，204 warm 2.92s（sidecar 同日 2.62s），
  hark 200（1.44s），UDP DNS 通（298ms），10MB 2.94MB/s。
- tsubasa HK：出口原生 HK（IPv6），204 0.69/0.66s（sidecar 0.69s），
  hark 200（1.96s），UDP DNS 通（309ms），10MB 3.96MB/s。
- tsubasa HK1：原生与 yamabiko sidecar 同日均不通（faketcp 握手
  能建会话、数据流断；udp 会话建不起来），属节点/服务端当前故障，
  非 fork 回归；其 US WARP 出口待节点恢复后补测。
- xhttp 原生（store 四节点，参数原样）：alice10g CDN TLS 与
  Reality 两节点出口/204 通（warm 约 2.0s/3.9s）；alice 两节点
  原生与 xray sidecar 同日均慢/失败。测试配置须带
  `dns.strategy=prefer_ipv4`，否则 Reality 节点域名解析到 IPv6
  地址拨号超时（AeroWrt 生成配置本就带 prefer_ipv4）。
- faketcp-auto 在路由器 root 下实际走 faketcp（HK1 显式 faketcp
  握手 325ms 建会话；udp 模式会话建不起来可对照），wire 流量
  直出 WAN、出口正确，无透明代理回环。
