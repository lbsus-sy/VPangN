package engine

import (
	"context"
	"fmt"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/shields"
)

// TelemetryTracker hooks into sing-box Router.AppendTracker to measure live upload/download throughput
// and detect every Shields-blocked connection (TCP/UDP/QUIC) for real-time stats and UI pulse events.
type TelemetryTracker struct {
	uploadTotal   atomic.Int64
	downloadTotal atomic.Int64
	activeConns   atomic.Int64

	rateMu         sync.Mutex
	lastSampleTime time.Time
	lastUpBytes    int64
	lastDownBytes  int64
	upPerSec       int64
	downPerSec     int64

	connSeq   atomic.Int64
	connsMu   sync.RWMutex
	activeMap map[string]*trackedConn

	shieldsStats *shields.StatsTracker
}

type trackedConn struct {
	id          string
	network     string
	protocol    string
	destination string
	outbound    string
	rule        string
	startedAt   time.Time
	upload      atomic.Int64
	download    atomic.Int64
}

var _ adapter.ConnectionTracker = (*TelemetryTracker)(nil)

// NewTelemetryTracker creates a router connection tracker linked to Shields stats.
func NewTelemetryTracker(shieldsStats *shields.StatsTracker) *TelemetryTracker {
	return &TelemetryTracker{
		lastSampleTime: time.Now(),
		activeMap:      make(map[string]*trackedConn),
		shieldsStats:   shieldsStats,
	}
}

func (t *TelemetryTracker) registerConn(metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) *trackedConn {
	id := fmt.Sprintf("c-%d", t.connSeq.Add(1))
	dest := metadata.Domain
	if dest == "" && metadata.Destination.IsFqdn() {
		dest = metadata.Destination.Fqdn
	}
	if dest == "" {
		dest = metadata.Destination.String()
	} else if metadata.Destination.Port > 0 {
		dest = fmt.Sprintf("%s:%d", dest, metadata.Destination.Port)
	}
	outTag := ""
	if matchOutbound != nil {
		outTag = matchOutbound.Tag()
	}
	ruleDesc := ""
	if matchedRule != nil {
		ruleDesc = matchedRule.String()
	}
	tc := &trackedConn{
		id:          id,
		network:     metadata.Network,
		protocol:    metadata.Protocol,
		destination: dest,
		outbound:    outTag,
		rule:        ruleDesc,
		startedAt:   time.Now(),
	}
	t.connsMu.Lock()
	t.activeMap[id] = tc
	t.connsMu.Unlock()
	return tc
}

func (t *TelemetryTracker) unregisterConn(id string) {
	t.connsMu.Lock()
	delete(t.activeMap, id)
	t.connsMu.Unlock()
}

// ActiveConnections returns a point-in-time snapshot of live connections sorted newest-first.
func (t *TelemetryTracker) ActiveConnections() []ActiveConnectionInfo {
	t.connsMu.RLock()
	out := make([]ActiveConnectionInfo, 0, len(t.activeMap))
	for _, tc := range t.activeMap {
		out = append(out, ActiveConnectionInfo{
			ID:            tc.id,
			Network:       tc.network,
			Protocol:      tc.protocol,
			Destination:   tc.destination,
			Outbound:      tc.outbound,
			Rule:          tc.rule,
			UploadBytes:   tc.upload.Load(),
			DownloadBytes: tc.download.Load(),
			StartedAt:     tc.startedAt.UTC().Format("15:04:05"),
		})
	}
	t.connsMu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID > out[j].ID
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

func (t *TelemetryTracker) RoutedConnection(
	ctx context.Context,
	conn net.Conn,
	metadata adapter.InboundContext,
	matchedRule adapter.Rule,
	matchOutbound adapter.Outbound,
) net.Conn {
	t.maybeRecordShieldBlock(metadata, matchedRule, matchOutbound)
	t.activeConns.Add(1)
	tc := t.registerConn(metadata, matchedRule, matchOutbound)
	return &countedConn{
		Conn:    conn,
		tracker: t,
		entry:   tc,
	}
}

func (t *TelemetryTracker) RoutedPacketConnection(
	ctx context.Context,
	conn N.PacketConn,
	metadata adapter.InboundContext,
	matchedRule adapter.Rule,
	matchOutbound adapter.Outbound,
) N.PacketConn {
	t.maybeRecordShieldBlock(metadata, matchedRule, matchOutbound)
	t.activeConns.Add(1)
	tc := t.registerConn(metadata, matchedRule, matchOutbound)
	return &countedPacketConn{
		PacketConn: conn,
		tracker:    t,
		entry:      tc,
	}
}

func (t *TelemetryTracker) RoutedFlow(
	ctx context.Context,
	metadata adapter.InboundContext,
	matchedRule adapter.Rule,
	matchOutbound adapter.Outbound,
) tun.FlowTracker {
	t.maybeRecordShieldBlock(metadata, matchedRule, matchOutbound)
	return nil
}

func (t *TelemetryTracker) maybeRecordShieldBlock(metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) {
	if t.shieldsStats == nil || matchOutbound == nil {
		return
	}
	tag := matchOutbound.Tag()
	if tag != shields.BlockOutboundTag && tag != schema.TagReject && tag != schema.TagAdBlock {
		return
	}
	domain := metadata.Domain
	if domain == "" && metadata.Destination.IsFqdn() {
		domain = metadata.Destination.Fqdn
	}
	if domain == "" {
		domain = metadata.Destination.AddrString()
	}
	ruleDesc := ""
	if matchedRule != nil {
		ruleDesc = matchedRule.String()
	}
	t.shieldsStats.RecordBlock(domain, metadata.Network, metadata.Protocol, ruleDesc)
}

// Snapshot computes up-to-date total bytes, instantaneous per-second rates, and active connections.
func (t *TelemetryTracker) Snapshot() TrafficStats {
	upNow := t.uploadTotal.Load()
	downNow := t.downloadTotal.Load()
	now := time.Now()

	t.rateMu.Lock()
	elapsed := now.Sub(t.lastSampleTime).Seconds()
	if elapsed >= 0.2 {
		t.upPerSec = int64(float64(upNow-t.lastUpBytes) / elapsed)
		t.downPerSec = int64(float64(downNow-t.lastDownBytes) / elapsed)
		if t.upPerSec < 0 {
			t.upPerSec = 0
		}
		if t.downPerSec < 0 {
			t.downPerSec = 0
		}
		t.lastUpBytes = upNow
		t.lastDownBytes = downNow
		t.lastSampleTime = now
	}
	upRate := t.upPerSec
	downRate := t.downPerSec
	t.rateMu.Unlock()

	return TrafficStats{
		UploadBytesTotal:    upNow,
		DownloadBytesTotal:  downNow,
		UploadBytesPerSec:   upRate,
		DownloadBytesPerSec: downRate,
		ActiveConnections:   t.activeConns.Load(),
		Timestamp:           now.UTC().Format(time.RFC3339),
	}
}

type countedConn struct {
	net.Conn
	tracker *TelemetryTracker
	entry   *trackedConn
	closed  atomic.Bool
}

func (c *countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		// Inbound read = client uploading data through proxy
		c.tracker.uploadTotal.Add(int64(n))
		if c.entry != nil {
			c.entry.upload.Add(int64(n))
		}
	}
	return n, err
}

func (c *countedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		// Inbound write = proxy delivering downloaded bytes to client
		c.tracker.downloadTotal.Add(int64(n))
		if c.entry != nil {
			c.entry.download.Add(int64(n))
		}
	}
	return n, err
}

func (c *countedConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		c.tracker.activeConns.Add(-1)
		if c.entry != nil {
			c.tracker.unregisterConn(c.entry.id)
		}
	}
	return c.Conn.Close()
}

func (c *countedConn) Upstream() any {
	return c.Conn
}

type countedPacketConn struct {
	N.PacketConn
	tracker *TelemetryTracker
	entry   *trackedConn
	closed  atomic.Bool
}

func (c *countedPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	dest, err := c.PacketConn.ReadPacket(buffer)
	if err == nil {
		n := int64(buffer.Len())
		c.tracker.uploadTotal.Add(n)
		if c.entry != nil {
			c.entry.upload.Add(n)
		}
	}
	return dest, err
}

func (c *countedPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	n := buffer.Len()
	err := c.PacketConn.WritePacket(buffer, destination)
	if err == nil && n > 0 {
		c.tracker.downloadTotal.Add(int64(n))
		if c.entry != nil {
			c.entry.download.Add(int64(n))
		}
	}
	return err
}

func (c *countedPacketConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		c.tracker.activeConns.Add(-1)
		if c.entry != nil {
			c.tracker.unregisterConn(c.entry.id)
		}
	}
	return c.PacketConn.Close()
}

func (c *countedPacketConn) Upstream() any {
	return c.PacketConn
}
