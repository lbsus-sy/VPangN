package engine

import (
	"context"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// NetworkRecoveryEvent is emitted whenever the watchdog detects a network topology change
// (Wi-Fi <-> Ethernet, link drop/restore, sleep/wake) and resets the tunnel network stack.
type NetworkRecoveryEvent struct {
	Timestamp           string `json:"timestamp"`
	Reason              string `json:"reason"`
	PreviousFingerprint string `json:"previous_fingerprint,omitempty"`
	CurrentFingerprint  string `json:"current_fingerprint,omitempty"`
	ResetSucceeded      bool   `json:"reset_succeeded"`
	Error               string `json:"error,omitempty"`
}

// NetworkWatchdogStatus exposes live watchdog state to GET /api/v1/system/status.
type NetworkWatchdogStatus struct {
	Active             bool                  `json:"active"`
	CurrentFingerprint string                `json:"current_fingerprint,omitempty"`
	RecoveryCount      int64                 `json:"recovery_count"`
	LastRecovery       *NetworkRecoveryEvent `json:"last_recovery,omitempty"`
}

// SnapshotFunc produces a deterministic string fingerprint of active physical network interfaces.
type SnapshotFunc func() (string, error)

// NetworkWatchdog monitors interface changes and triggers debounced tunnel resets without restarting WinTUN.
type NetworkWatchdog struct {
	PollInterval time.Duration
	Debounce     time.Duration
	Snapshot     SnapshotFunc
	OnRecover    func(reason string) error

	mu            sync.RWMutex
	active        bool
	lastFP        string
	recoveryCount int64
	lastEvent     *NetworkRecoveryEvent
	cancel        context.CancelFunc
	done          chan struct{}
	subscribers   map[int]chan NetworkRecoveryEvent
	nextSubID     int
}

// NewNetworkWatchdog creates a network topology change monitor with sensible production defaults.
func NewNetworkWatchdog(onRecover func(reason string) error) *NetworkWatchdog {
	return &NetworkWatchdog{
		PollInterval: 2 * time.Second,
		Debounce:     1200 * time.Millisecond,
		Snapshot:     DefaultInterfaceFingerprint,
		OnRecover:    onRecover,
		subscribers:  make(map[int]chan NetworkRecoveryEvent),
	}
}

// Start begins background monitoring of network interface changes.
func (w *NetworkWatchdog) Start(parentCtx context.Context) {
	w.mu.Lock()
	if w.active {
		w.mu.Unlock()
		return
	}
	if w.PollInterval <= 0 {
		w.PollInterval = 2 * time.Second
	}
	if w.Debounce < 0 {
		w.Debounce = 0
	}
	if w.Snapshot == nil {
		w.Snapshot = DefaultInterfaceFingerprint
	}

	if fp, err := w.Snapshot(); err == nil {
		w.lastFP = fp
	}
	ctx, cancel := context.WithCancel(parentCtx)
	w.cancel = cancel
	w.done = make(chan struct{})
	w.active = true
	w.mu.Unlock()

	go w.loop(ctx)
}

// Stop halts background monitoring gracefully.
func (w *NetworkWatchdog) Stop() {
	w.mu.Lock()
	if !w.active {
		w.mu.Unlock()
		return
	}
	cancel := w.cancel
	done := w.done
	w.active = false
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (w *NetworkWatchdog) loop(ctx context.Context) {
	defer close(w.done)
	ticker := time.NewTicker(w.PollInterval)
	defer ticker.Stop()

	var pendingFP string
	var pendingSince time.Time
	hasPending := false

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fp, err := w.Snapshot()
			if err != nil {
				continue
			}

			w.mu.RLock()
			prev := w.lastFP
			w.mu.RUnlock()

			if fp != prev {
				if !hasPending || fp != pendingFP {
					pendingFP = fp
					pendingSince = time.Now()
					hasPending = true
				}
				if time.Since(pendingSince) >= w.Debounce {
					hasPending = false
					reason := "network_interface_changed"
					if prev == "" && fp != "" {
						reason = "network_restored"
					} else if prev != "" && fp == "" {
						reason = "network_disconnected"
					}
					w.executeRecovery(reason, prev, fp)
				}
			} else {
				hasPending = false
			}
		}
	}
}

// TriggerRecovery runs an immediate recovery (e.g. on Windows power resume or user manual trigger).
func (w *NetworkWatchdog) TriggerRecovery(reason string) NetworkRecoveryEvent {
	snapFn := w.Snapshot
	if snapFn == nil {
		snapFn = DefaultInterfaceFingerprint
	}
	fp, _ := snapFn()
	w.mu.RLock()
	prev := w.lastFP
	w.mu.RUnlock()
	return w.executeRecovery(reason, prev, fp)
}

func (w *NetworkWatchdog) executeRecovery(reason, prevFP, curFP string) NetworkRecoveryEvent {
	var recErr error
	if w.OnRecover != nil {
		recErr = w.OnRecover(reason)
	}

	ev := NetworkRecoveryEvent{
		Timestamp:           time.Now().UTC().Format(time.RFC3339),
		Reason:              reason,
		PreviousFingerprint: prevFP,
		CurrentFingerprint:  curFP,
		ResetSucceeded:      recErr == nil,
	}
	if recErr != nil {
		ev.Error = recErr.Error()
	}

	w.mu.Lock()
	w.lastFP = curFP
	w.recoveryCount++
	evCopy := ev
	w.lastEvent = &evCopy
	subs := make([]chan NetworkRecoveryEvent, 0, len(w.subscribers))
	for _, ch := range w.subscribers {
		subs = append(subs, ch)
	}
	w.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
	return ev
}

// Status returns a thread-safe snapshot of watchdog state.
func (w *NetworkWatchdog) Status() NetworkWatchdogStatus {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var last *NetworkRecoveryEvent
	if w.lastEvent != nil {
		c := *w.lastEvent
		last = &c
	}
	return NetworkWatchdogStatus{
		Active:             w.active,
		CurrentFingerprint: w.lastFP,
		RecoveryCount:      w.recoveryCount,
		LastRecovery:       last,
	}
}

// Subscribe listens for live network recovery events.
func (w *NetworkWatchdog) Subscribe() (<-chan NetworkRecoveryEvent, func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id := w.nextSubID
	w.nextSubID++
	ch := make(chan NetworkRecoveryEvent, 16)
	w.subscribers[id] = ch
	return ch, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if existing, ok := w.subscribers[id]; ok {
			delete(w.subscribers, id)
			close(existing)
		}
	}
}

// DefaultInterfaceFingerprint hashes active physical non-loopback non-TUN interfaces and unicast IPs.
func DefaultInterfaceFingerprint() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	var entries []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lowerName := strings.ToLower(iface.Name)
		if strings.Contains(lowerName, "vpangn") || strings.Contains(lowerName, "wintun") || strings.Contains(lowerName, "sing-tun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		var ipStrs []string
		for _, a := range addrs {
			s := a.String()
			if strings.HasPrefix(s, "169.254.") || strings.HasPrefix(s, "fe80:") {
				continue
			}
			ipStrs = append(ipStrs, s)
		}
		if len(ipStrs) == 0 {
			continue
		}
		sort.Strings(ipStrs)
		entries = append(entries, iface.Name+"="+strings.Join(ipStrs, ","))
	}
	sort.Strings(entries)
	return strings.Join(entries, ";"), nil
}
