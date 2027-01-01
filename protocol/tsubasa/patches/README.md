# tsubasa 上游补丁（未随模块依赖自动生效）

本目录的补丁针对 `github.com/AFK-in-RL/tsubasa v1.314.3`，在 scratch 副本上
应用并通过 linux/windows/darwin/android 构建验证，但**没有**通过 replace
vendoring 进本 fork：fork 只以普通模块依赖引入 tsubasa，补丁文件本身不改变
构建产物。需要补丁生效的构建（AeroWrt 路由器）二选一：

1. 构建时用 `go build -overlay` 把补丁改动的 7 个文件替换为打过补丁的副本；或
2. 把 tsubasa 副本放进构建树、应用本补丁后用 `replace` 指向它。

## 0001-faketcp-control.patch

问题：`relay.Config.Control` 只作用于 UDP wire 的 socket（`dialUDP`）。
fake-TCP wire 的 `dialFakeTCP` 用无 Control 的 `net.Dial("udp", ...)` 探源 IP，
raw socket（`internal/faketcp`）也没有 Control 入口。路由器上 sing-box 靠
SO_MARK / 绑接口把 outbound wire 排除在透明代理之外时，fake-TCP 包不带标记，
会被 tproxy 再次捕获（回环）或走错出口。

补丁：把 `Config.Control` 线程进 `dialFakeTCP`（探针 socket 与 MTU 探针都带
Control，源 IP 即标记/绑定路由给的地址），新增
`faketcp.DialWithControl`，Linux raw socket 创建后、发包前在 raw socket 上
执行 Control（SO_MARK / SO_BINDTODEVICE 等价物）。Windows（WinDivert）与
Darwin 的 `openRawSock` 接受参数但忽略；无 raw socket 平台的 stub 同步签名。

## 不打补丁时的兜底

AeroWrt 直连清单把 tsubasa 服务器 IP（及 also 地址）列为直连：UDP wire 本来
就经 Control 防回环，fake-TCP 包则靠直连规则绕开透明代理。代价是服务器 IP
变更时清单要同步，且只覆盖列出的地址。Android 不受影响：faketcp-auto 在
Android 降级 udp（见 outbound 实现），显式 faketcp 直接报错。
