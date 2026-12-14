package parser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vpangn/vpangn/core/schema"
)

// SubscriptionResult wraps parsed nodes and optional traffic quota metadata from a subscription URL.
type SubscriptionResult struct {
	Title    string                          `json:"title,omitempty"`
	Nodes    []schema.NodeConfig             `json:"nodes"`
	Traffic  *schema.SubscriptionTrafficInfo `json:"traffic_info,omitempty"`
	Warnings []string                        `json:"warnings,omitempty"`
}

// ParseUserInfoHeader parses the standard Subscription-Userinfo header:
// e.g. "upload=1024; download=2048; total=107374182400; expire=1799999999"
func ParseUserInfoHeader(header string) *schema.SubscriptionTrafficInfo {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return nil
	}
	info := &schema.SubscriptionTrafficInfo{}
	matched := false
	for _, part := range strings.Split(trimmed, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		val, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(kv[0])) {
		case "upload":
			info.UploadBytes = val
			matched = true
		case "download":
			info.DownloadBytes = val
			matched = true
		case "total":
			info.TotalBytes = val
			matched = true
		case "expire":
			info.ExpireUnix = val
			matched = true
		}
	}
	if !matched {
		return nil
	}
	return info
}

// FetchSubscription downloads and parses a remote subscription URL into NodeConfig entries.
func FetchSubscription(ctx context.Context, client *http.Client, subURL string, userAgent string) (*SubscriptionResult, error) {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "VPangN/1.1 (sing-box; clash-meta; v2rayN)"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, subURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create subscription request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch subscription: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("subscription returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20)) // 8 MiB cap
	if err != nil {
		return nil, fmt.Errorf("read subscription body: %w", err)
	}

	nodes, warnings := ParseAutoContent(string(body))
	traffic := ParseUserInfoHeader(resp.Header.Get("Subscription-Userinfo"))
	title := parseProfileTitle(resp.Header.Get("Profile-Title"))
	return &SubscriptionResult{
		Title:    title,
		Nodes:    nodes,
		Traffic:  traffic,
		Warnings: warnings,
	}, nil
}

func parseProfileTitle(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "base64:") {
		if decoded, err := decodeBase64Flexible(trimmed[7:]); err == nil && strings.TrimSpace(decoded) != "" {
			return strings.TrimSpace(decoded)
		}
	}
	return trimmed
}
