package engine

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/x/list"
)

// AndroidTunCallbacks connects Android's VpnService (tunFd + protect(fd)) into sing-box's PlatformInterface.
type AndroidTunCallbacks struct {
	OpenTun func(mtu int32, ipv4Cidr string, ipv6Cidr string, dnsServer string, strictRoute bool) (int32, error)
	Protect func(fd int32) bool
}

// AndroidPlatformAdapter implements sing-box adapter.PlatformInterface for Android VpnService.
type AndroidPlatformAdapter struct {
	cb             AndroidTunCallbacks
	networkManager adapter.NetworkManager

	mu             sync.Mutex
	myTunName      string
	myTunAddresses []netip.Addr
	monitor        *androidDefaultInterfaceMonitor
}

var _ adapter.PlatformInterface = (*AndroidPlatformAdapter)(nil)

// NewAndroidPlatformAdapter creates an adapter bridging Android VpnService into sing-box.
func NewAndroidPlatformAdapter(cb AndroidTunCallbacks) *AndroidPlatformAdapter {
	return &AndroidPlatformAdapter{cb: cb}
}

func (a *AndroidPlatformAdapter) Initialize(networkManager adapter.NetworkManager) error {
	a.mu.Lock()
	a.networkManager = networkManager
	a.mu.Unlock()
	return nil
}

func (a *AndroidPlatformAdapter) UsePlatformAutoDetectInterfaceControl() bool {
	return a.cb.Protect != nil
}

func (a *AndroidPlatformAdapter) AutoDetectInterfaceControl(fd int) error {
	if a.cb.Protect == nil {
		return nil
	}
	if !a.cb.Protect(int32(fd)) {
		return fmt.Errorf("android VpnService.protect(%d) returned false", fd)
	}
	return nil
}

func (a *AndroidPlatformAdapter) UsePlatformInterface() bool {
	return a.cb.OpenTun != nil
}

func (a *AndroidPlatformAdapter) OpenInterface(options *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
	if a.cb.OpenTun == nil {
		return nil, errors.New("android OpenTun callback not configured")
	}

	ipv4 := "172.19.0.1/30"
	if len(options.Inet4Address) > 0 {
		ipv4 = options.Inet4Address[0].String()
	}
	ipv6 := ""
	if len(options.Inet6Address) > 0 {
		ipv6 = options.Inet6Address[0].String()
	}
	dnsAddr := "172.19.0.2"
	if addrs, err := options.DNSServerAddress(); err == nil && len(addrs) > 0 {
		dnsAddr = addrs[0].String()
	}
	mtu := int32(options.MTU)
	if mtu <= 0 {
		mtu = 1400
	}

	tunFd, err := a.cb.OpenTun(mtu, ipv4, ipv6, dnsAddr, options.StrictRoute)
	if err != nil {
		return nil, fmt.Errorf("android OpenTun failed: %w", err)
	}
	if tunFd < 0 {
		return nil, fmt.Errorf("android OpenTun returned invalid fd %d", tunFd)
	}

	dupFd, err := dupTunFD(int(tunFd))
	if err != nil {
		return nil, fmt.Errorf("dup android tun fd %d: %w", tunFd, err)
	}

	options.FileDescriptor = dupFd
	if options.Name == "" {
		options.Name = "tun0"
	}
	if options.InterfaceMonitor != nil {
		options.InterfaceMonitor.RegisterMyInterface(options.Name)
	}

	var addrs []netip.Addr
	for _, p := range options.Inet4Address {
		addrs = append(addrs, p.Addr())
	}
	for _, p := range options.Inet6Address {
		addrs = append(addrs, p.Addr())
	}
	a.mu.Lock()
	a.myTunName = options.Name
	a.myTunAddresses = addrs
	a.mu.Unlock()

	return tun.New(*options)
}

func (a *AndroidPlatformAdapter) ProcessPlatformOptions(_ option.TunPlatformOptions) error {
	return nil
}

func (a *AndroidPlatformAdapter) UsePlatformDefaultInterfaceMonitor() bool {
	return true
}

func (a *AndroidPlatformAdapter) CreateDefaultInterfaceMonitor(log logger.Logger) tun.DefaultInterfaceMonitor {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.monitor == nil {
		a.monitor = &androidDefaultInterfaceMonitor{
			parent: a,
			logger: log,
		}
	}
	return a.monitor
}

// UpdateDefaultInterface notifies sing-box when Android's ConnectivityManager detects an active network change.
func (a *AndroidPlatformAdapter) UpdateDefaultInterface(interfaceName string, interfaceIndex int32) {
	a.mu.Lock()
	mon := a.monitor
	a.mu.Unlock()
	if mon != nil {
		mon.updateDefaultInterface(interfaceName, int(interfaceIndex))
	}
}

func (a *AndroidPlatformAdapter) UsePlatformNetworkInterfaces() bool {
	return false
}

func (a *AndroidPlatformAdapter) NetworkInterfaces() ([]adapter.NetworkInterface, error) {
	return nil, nil
}

func (a *AndroidPlatformAdapter) UnderNetworkExtension() bool                { return false }
func (a *AndroidPlatformAdapter) UnderAppStore() bool                        { return false }
func (a *AndroidPlatformAdapter) NetworkExtensionIncludeAllNetworks() bool   { return false }
func (a *AndroidPlatformAdapter) ClearDNSCache()                             {}
func (a *AndroidPlatformAdapter) RequestPermissionForWIFIState() error       { return nil }
func (a *AndroidPlatformAdapter) ReadWIFIState(_ context.Context) adapter.WIFIState {
	return adapter.WIFIState{}
}
func (a *AndroidPlatformAdapter) UsePlatformConnectionOwnerFinder() bool { return false }
func (a *AndroidPlatformAdapter) FindConnectionOwner(_ *adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	return nil, os.ErrInvalid
}
func (a *AndroidPlatformAdapter) UsePlatformWIFIMonitor() bool           { return false }
func (a *AndroidPlatformAdapter) UsePlatformNotification() bool          { return false }
func (a *AndroidPlatformAdapter) SendNotification(_ *adapter.Notification) error { return nil }
func (a *AndroidPlatformAdapter) CancelNotification(_ string, _ int32) error     { return nil }
func (a *AndroidPlatformAdapter) MyInterfaceAddress() []netip.Addr {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]netip.Addr, len(a.myTunAddresses))
	copy(out, a.myTunAddresses)
	return out
}
func (a *AndroidPlatformAdapter) UsePlatformNeighborResolver() bool                       { return false }
func (a *AndroidPlatformAdapter) StartNeighborMonitor(_ adapter.NeighborUpdateListener) error { return nil }
func (a *AndroidPlatformAdapter) CloseNeighborMonitor(_ adapter.NeighborUpdateListener) error { return nil }
func (a *AndroidPlatformAdapter) UsePlatformShell() bool                                  { return false }
func (a *AndroidPlatformAdapter) CheckPlatformShell() error                               { return os.ErrInvalid }
func (a *AndroidPlatformAdapter) OpenShellSession(_ *adapter.PlatformUser, _ string, _ []string, _ string, _ int32, _ int32) (adapter.ShellSession, error) {
	return nil, os.ErrInvalid
}
func (a *AndroidPlatformAdapter) LookupUser(_ string) (*adapter.PlatformUser, error) {
	return nil, os.ErrInvalid
}
func (a *AndroidPlatformAdapter) LookupSFTPServer() (string, error)   { return "", os.ErrInvalid }
func (a *AndroidPlatformAdapter) ReadSystemSSHHostKey() ([]byte, error) { return nil, os.ErrInvalid }
func (a *AndroidPlatformAdapter) TailscaleHostname() string           { return "" }
func (a *AndroidPlatformAdapter) UsePlatformBridge() bool             { return false }
func (a *AndroidPlatformAdapter) CreateBridge(_ adapter.BridgeOptions) (adapter.BridgeSession, error) {
	return nil, os.ErrInvalid
}

type androidDefaultInterfaceMonitor struct {
	parent       *AndroidPlatformAdapter
	logger       logger.Logger
	mu           sync.Mutex
	defaultIface *control.Interface
	callbacks    list.List[tun.DefaultInterfaceUpdateCallback]
	myInterfaces []string
}

var _ tun.DefaultInterfaceMonitor = (*androidDefaultInterfaceMonitor)(nil)

func (m *androidDefaultInterfaceMonitor) Start() error { return nil }
func (m *androidDefaultInterfaceMonitor) Close() error { return nil }

func (m *androidDefaultInterfaceMonitor) DefaultInterface() *control.Interface {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.defaultIface
}

func (m *androidDefaultInterfaceMonitor) OverrideAndroidVPN() bool { return false }
func (m *androidDefaultInterfaceMonitor) AndroidVPNEnabled() bool  { return false }

func (m *androidDefaultInterfaceMonitor) RegisterCallback(cb tun.DefaultInterfaceUpdateCallback) *list.Element[tun.DefaultInterfaceUpdateCallback] {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.callbacks.PushBack(cb)
}

func (m *androidDefaultInterfaceMonitor) UnregisterCallback(el *list.Element[tun.DefaultInterfaceUpdateCallback]) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks.Remove(el)
}

func (m *androidDefaultInterfaceMonitor) RegisterMyInterface(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.myInterfaces = append(m.myInterfaces, name)
}

func (m *androidDefaultInterfaceMonitor) MyInterfaces() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.myInterfaces))
	copy(out, m.myInterfaces)
	return out
}

func (m *androidDefaultInterfaceMonitor) updateDefaultInterface(name string, index int) {
	m.parent.mu.Lock()
	nm := m.parent.networkManager
	m.parent.mu.Unlock()

	if nm != nil {
		_ = nm.UpdateInterfaces()
	}

	m.mu.Lock()
	var iface *control.Interface
	if nm != nil {
		if index > 0 {
			if found, err := nm.InterfaceFinder().ByIndex(index); err == nil {
				iface = found
			}
		}
		if iface == nil && name != "" {
			if found, err := nm.InterfaceFinder().ByName(name); err == nil {
				iface = found
			}
		}
	}
	if iface == nil && name != "" {
		iface = &control.Interface{Index: index, Name: name}
	}
	m.defaultIface = iface
	cbs := m.callbacks.Array()
	m.mu.Unlock()

	for _, cb := range cbs {
		cb(iface, 0)
	}
}
