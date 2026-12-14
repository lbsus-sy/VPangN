package engine

import (
	"context"
	"net"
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

	shieldsStats *shields.StatsTracker
}

var _ adapter.ConnectionTracker = (*TelemetryTracker)(nil)

// NewTelemetryTracker creates a router connection tracker linked to Shields stats.
func NewTelemetryTracker(shieldsStats *shields.StatsTracker) *TelemetryTracker {
	return &TelemetryTracker{
		lastSampleTime: time.Now(),
		shieldsStats:   shieldsStats,
	}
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
	return &countedConn{
		Conn:    conn,
		tracker: t,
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
	return &countedPacketConn{
		PacketConn: conn,
		tracker:    t,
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
	closed  atomic.Bool
}

func (c *countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		// Inbound read = client uploading data through proxy
		c.tracker.uploadTotal.Add(int64(n))
	}
	return n, err
}

func (c *countedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		// Inbound write = proxy delivering downloaded bytes to client
		c.tracker.downloadTotal.Add(int64(n))
	}
	return n, err
}

func (c *countedConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		c.tracker.activeConns.Add(-1)
	}
	return c.Conn.Close()
}

func (c *countedConn) Upstream() any {
	return c.Conn
}

type countedPacketConn struct {
	N.PacketConn
	tracker *TelemetryTracker
	closed  atomic.Bool
}

func (c *countedPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	dest, err := c.PacketConn.ReadPacket(buffer)
	if err == nil {
		c.tracker.uploadTotal.Add(int64(buffer.Len()))
	}
	return dest, err
}

func (c *countedPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	n := buffer.Len()
	err := c.PacketConn.WritePacket(buffer, destination)
	if err == nil && n > 0 {
		c.tracker.downloadTotal.Add(int64(n))
	}
	return err
}

func (c *countedPacketConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		c.tracker.activeConns.Add(-1)
	}
	return c.PacketConn.Close()
}

func (c *countedPacketConn) Upstream() any {
	return c.PacketConn
}
