package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service/pause"
)

// neko: 钉住 NoDefaultInterface 守卫（NEKO.md #15）——平台监视器从不报告默认接口时，
// PostStart 与 dispatchInterfaceUpdateLocked 都不暂停网络、不记 missing default interface；
// 监视器不声明该能力、或 bindInterface 模式下绑定接口缺失时，仍按上游暂停并报错。

type nekoSilentMonitor struct {
	silent bool
}

func (m *nekoSilentMonitor) Start() error                         { return nil }
func (m *nekoSilentMonitor) Close() error                         { return nil }
func (m *nekoSilentMonitor) DefaultInterface() *control.Interface { return nil }
func (m *nekoSilentMonitor) NoDefaultInterface() bool             { return m.silent }
func (m *nekoSilentMonitor) OverrideAndroidVPN() bool             { return false }
func (m *nekoSilentMonitor) AndroidVPNEnabled() bool              { return false }
func (m *nekoSilentMonitor) RegisterCallback(tun.DefaultInterfaceUpdateCallback) *list.Element[tun.DefaultInterfaceUpdateCallback] {
	return nil
}
func (m *nekoSilentMonitor) UnregisterCallback(*list.Element[tun.DefaultInterfaceUpdateCallback]) {}
func (m *nekoSilentMonitor) RegisterMyInterface(string)                                           {}
func (m *nekoSilentMonitor) MyInterfaces() []string                                               { return nil }

type nekoCountingPause struct {
	pause.Manager
	networkPauses int
}

func (p *nekoCountingPause) NetworkPause() { p.networkPauses++ }
func (p *nekoCountingPause) NetworkWake()  {}

type nekoCountingLogger struct {
	logger.ContextLogger
	errors int
}

func (l *nekoCountingLogger) Error(args ...any) { l.errors++ }

func newNekoNetworkManager(silent bool, bindInterface string) (*NetworkManager, *nekoCountingPause, *nekoCountingLogger) {
	pauseManager := &nekoCountingPause{}
	log := &nekoCountingLogger{}
	manager := &NetworkManager{
		logger:           log,
		interfaceMonitor: &nekoSilentMonitor{silent: silent},
		pauseManager:     pauseManager,
		defaultOptions:   adapter.NetworkOptions{BindInterface: bindInterface},
	}
	return manager, pauseManager, log
}

func TestNekoNoDefaultInterfaceDispatch(t *testing.T) {
	manager, pauseManager, log := newNekoNetworkManager(true, "")
	manager.dispatchInterfaceUpdateLocked()
	if pauseManager.networkPauses != 0 || log.errors != 0 {
		t.Fatalf("silent monitor: pauses=%d errors=%d, want 0/0", pauseManager.networkPauses, log.errors)
	}

	manager, pauseManager, log = newNekoNetworkManager(false, "")
	manager.dispatchInterfaceUpdateLocked()
	if pauseManager.networkPauses != 1 || log.errors != 1 {
		t.Fatalf("reporting monitor: pauses=%d errors=%d, want 1/1", pauseManager.networkPauses, log.errors)
	}

	// bindInterface 模式不走守卫：绑定接口缺失仍暂停并报错
	manager, pauseManager, log = newNekoNetworkManager(true, "eth0")
	manager.dispatchInterfaceUpdateLocked()
	if pauseManager.networkPauses != 1 || log.errors != 1 {
		t.Fatalf("bind interface mode: pauses=%d errors=%d, want 1/1", pauseManager.networkPauses, log.errors)
	}
}

func TestNekoNoDefaultInterfacePostStart(t *testing.T) {
	manager, pauseManager, log := newNekoNetworkManager(true, "")
	scope := adapter.NewScope(context.Background(), log)
	if err := manager.Start(adapter.StartStatePostStart, scope); err != nil {
		t.Fatal(err)
	}
	if pauseManager.networkPauses != 0 || log.errors != 0 {
		t.Fatalf("silent monitor: pauses=%d errors=%d, want 0/0", pauseManager.networkPauses, log.errors)
	}
	if manager.initialInterface != nil || manager.networkResetPending {
		t.Fatalf("silent monitor: initialInterface=%v networkResetPending=%v, want nil/false",
			manager.initialInterface, manager.networkResetPending)
	}

	manager, pauseManager, log = newNekoNetworkManager(false, "")
	scope = adapter.NewScope(context.Background(), log)
	if err := manager.Start(adapter.StartStatePostStart, scope); err != nil {
		t.Fatal(err)
	}
	if pauseManager.networkPauses != 1 || log.errors != 1 {
		t.Fatalf("reporting monitor: pauses=%d errors=%d, want 1/1", pauseManager.networkPauses, log.errors)
	}
}
