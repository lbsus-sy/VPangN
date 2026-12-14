package warp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"sort"
	"sync"
	"time"
)

// EndpointCandidate represents a Cloudflare WARP IP + UDP port pair to probe.
type EndpointCandidate struct {
	IP   string `json:"ip"`
	Port uint16 `json:"port"`
}

// ScanResult captures the reachability and RTT of a scanned WARP endpoint.
type ScanResult struct {
	IP        string        `json:"ip"`
	Port      uint16        `json:"port"`
	Latency   time.Duration `json:"-"`
	LatencyMs int           `json:"latency_ms"`
	Reachable bool          `json:"reachable"`
	Error     string        `json:"error,omitempty"`
}

// Prober measures round-trip latency to a candidate WARP endpoint.
type Prober func(ctx context.Context, ip string, port uint16) (time.Duration, error)

// Scanner probes Cloudflare WARP Anycast endpoints concurrently to select the lowest-latency entry.
type Scanner struct {
	Prober      Prober
	Timeout     time.Duration
	Concurrency int
}

// NewScanner creates a Scanner with sensible defaults.
func NewScanner() *Scanner {
	return &Scanner{
		Prober:      DefaultUDPHandshakeProber,
		Timeout:     1500 * time.Millisecond,
		Concurrency: 16,
	}
}

// DefaultAnycastCIDRs returns standard Cloudflare WARP Anycast IPv4 prefixes.
func DefaultAnycastCIDRs() []string {
	return []string{
		"162.159.192.0/24",
		"162.159.193.0/24",
		"162.159.195.0/24",
		"188.114.96.0/24",
		"188.114.97.0/24",
	}
}

// DefaultWARPPorts returns the standard Cloudflare WARP WireGuard UDP ports prioritized by reliability.
func DefaultWARPPorts() []uint16 {
	return []uint16{2408, 4500, 500, 1701, 854, 859, 864, 878, 880, 890}
}

// CuratedWARPCandidates returns Cloudflare's official Anycast endpoints across reliable WireGuard UDP ports.
func CuratedWARPCandidates() []EndpointCandidate {
	return []EndpointCandidate{
		{IP: "engage.cloudflareclient.com", Port: 2408},
		{IP: "engage.cloudflareclient.com", Port: 4500},
		{IP: "engage.cloudflareclient.com", Port: 500},
		{IP: "engage.cloudflareclient.com", Port: 1701},
		{IP: "162.159.192.1", Port: 2408},
		{IP: "162.159.193.1", Port: 2408},
		{IP: "162.159.195.1", Port: 4500},
		{IP: "188.114.96.1", Port: 2408},
		{IP: "188.114.97.1", Port: 4500},
	}
}

// SampleCandidates expands CIDR prefixes and ports into a bounded randomized candidate list.
func SampleCandidates(cidrs []string, ports []uint16, maxCount int) []EndpointCandidate {
	if len(cidrs) == 0 {
		cidrs = DefaultAnycastCIDRs()
	}
	if len(ports) == 0 {
		ports = DefaultWARPPorts()
	}
	if maxCount <= 0 {
		maxCount = 32
	}

	var ips []string
	for _, raw := range cidrs {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			if addr, addrErr := netip.ParseAddr(raw); addrErr == nil {
				ips = append(ips, addr.String())
			}
			continue
		}
		if !prefix.Addr().Is4() {
			continue
		}
		base := prefix.Masked().Addr().As4()
		baseUint := binary.BigEndian.Uint32(base[:])
		hostBits := 32 - prefix.Bits()
		if hostBits > 12 {
			hostBits = 12
		}
		total := uint32(1) << hostBits
		step := uint32(1)
		if total > 64 {
			step = total / 64
		}
		for offset := uint32(1); offset < total-1; offset += step {
			var b [4]byte
			binary.BigEndian.PutUint32(b[:], baseUint+offset)
			ips = append(ips, netip.AddrFrom4(b).String())
		}
	}

	if len(ips) == 0 {
		return nil
	}

	rand.Shuffle(len(ips), func(i, j int) { ips[i], ips[j] = ips[j], ips[i] })

	candidates := make([]EndpointCandidate, 0, maxCount)
	for i := 0; i < len(ips) && len(candidates) < maxCount; i++ {
		port := ports[i%len(ports)]
		candidates = append(candidates, EndpointCandidate{
			IP:   ips[i],
			Port: port,
		})
	}
	return candidates
}

// Scan tests candidates concurrently and returns results sorted by reachability then lowest latency.
func (s *Scanner) Scan(ctx context.Context, candidates []EndpointCandidate) []ScanResult {
	if len(candidates) == 0 {
		return nil
	}
	prober := s.Prober
	if prober == nil {
		prober = DefaultUDPHandshakeProber
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	concurrency := s.Concurrency
	if concurrency <= 0 {
		concurrency = 16
	}
	if concurrency > len(candidates) {
		concurrency = len(candidates)
	}

	results := make([]ScanResult, len(candidates))
	jobs := make(chan int, len(candidates))
	for i := range candidates {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	wg.Add(concurrency)
	for w := 0; w < concurrency; w++ {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				c := candidates[idx]
				probeCtx, cancel := context.WithTimeout(ctx, timeout)
				rtt, err := prober(probeCtx, c.IP, c.Port)
				cancel()

				res := ScanResult{
					IP:   c.IP,
					Port: c.Port,
				}
				if err != nil {
					res.Reachable = false
					res.Error = err.Error()
				} else {
					res.Reachable = true
					res.Latency = rtt
					res.LatencyMs = int(rtt.Milliseconds())
					if res.LatencyMs == 0 && rtt > 0 {
						res.LatencyMs = 1
					}
				}
				results[idx] = res
			}
		}()
	}
	wg.Wait()

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Reachable != results[j].Reachable {
			return results[i].Reachable
		}
		if !results[i].Reachable {
			return false
		}
		return results[i].Latency < results[j].Latency
	})
	return results
}

// PickFastest scans the given candidates and returns the best reachable endpoint.
func (s *Scanner) PickFastest(ctx context.Context, candidates []EndpointCandidate) (*ScanResult, error) {
	results := s.Scan(ctx, candidates)
	for i := range results {
		if results[i].Reachable {
			return &results[i], nil
		}
	}
	return nil, errors.New("no reachable WARP endpoints found")
}

// DefaultUDPHandshakeProber probes a WARP endpoint over UDP only (never lying with TCP 443 fallback
// when UDP is firewalled). For production scanning, api.Server injects a real WireGuard trace prober.
func DefaultUDPHandshakeProber(ctx context.Context, ip string, port uint16) (time.Duration, error) {
	addr := net.JoinHostPort(ip, fmt.Sprintf("%d", port))
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "udp", addr)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	packet := make([]byte, 148)
	packet[0] = 0x01
	start := time.Now()
	if _, err := conn.Write(packet); err != nil {
		return 0, err
	}

	buf := make([]byte, 128)
	_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := conn.Read(buf); err != nil {
		return 0, fmt.Errorf("udp %s no wireguard response: %w", addr, err)
	}
	return time.Since(start), nil
}
