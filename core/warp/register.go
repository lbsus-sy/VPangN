package warp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultAPIBaseURL = "https://api.cloudflareclient.com"
	DefaultAPIVersion = "v0a2158"
)

// Registrar handles automatic registration against the Cloudflare WARP API.
type Registrar struct {
	BaseURL    string
	APIVersion string
	HTTPClient *http.Client
}

// NewRegistrar returns a Registrar configured for Cloudflare WARP production API.
func NewRegistrar() *Registrar {
	return &Registrar{
		BaseURL:    DefaultAPIBaseURL,
		APIVersion: DefaultAPIVersion,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type registerRequest struct {
	Key          string `json:"key"`
	InstallID    string `json:"install_id"`
	FCMToken     string `json:"fcm_token"`
	TOS          string `json:"tos"`
	Type         string `json:"type"`
	Model        string `json:"model"`
	SerialNumber string `json:"serial_number"`
	Locale       string `json:"locale"`
}

type registerResponse struct {
	ID      string `json:"id"`
	Token   string `json:"token"`
	Account struct {
		License string `json:"license"`
	} `json:"account"`
	Config struct {
		ClientID  string `json:"client_id"`
		Interface struct {
			Addresses struct {
				V4 string `json:"v4"`
				V6 string `json:"v6"`
			} `json:"addresses"`
		} `json:"interface"`
		Peers []struct {
			PublicKey string `json:"public_key"`
			Endpoint  struct {
				V4   string `json:"v4"`
				V6   string `json:"v6"`
				Host string `json:"host"`
			} `json:"endpoint"`
		} `json:"peers"`
	} `json:"config"`
}

// Register creates a fresh WireGuard keypair and registers a new WARP device.
func (r *Registrar) Register(ctx context.Context) (*Account, error) {
	privKey, pubKey, err := GenerateKeyPair()
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(r.BaseURL, "/")
	if baseURL == "" {
		baseURL = DefaultAPIBaseURL
	}
	apiVer := r.APIVersion
	if apiVer == "" {
		apiVer = DefaultAPIVersion
	}
	client := r.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	payload := registerRequest{
		Key:    pubKey,
		TOS:    now,
		Type:   "Android",
		Model:  "VPangN",
		Locale: "en_US",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/%s/reg", baseURL, apiVer)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("User-Agent", "okhttp/3.12.1")
	req.Header.Set("CF-Client-Version", "a-6.11-2223")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("warp api request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read warp response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("warp api returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed registerResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("decode warp response: %w", err)
	}
	if parsed.ID == "" {
		return nil, errors.New("warp api response missing account id")
	}

	reserved, err := DecodeReserved(parsed.Config.ClientID)
	if err != nil {
		return nil, err
	}

	peerPub := DefaultCloudflarePeerPublicKey
	epHost := DefaultWARPEndpointHost
	epPort := uint16(DefaultWARPEndpointPort)
	if len(parsed.Config.Peers) > 0 {
		peer := parsed.Config.Peers[0]
		if peer.PublicKey != "" {
			peerPub = peer.PublicKey
		}
		if peer.Endpoint.Host != "" {
			if h, p, splitErr := net.SplitHostPort(peer.Endpoint.Host); splitErr == nil {
				epHost = h
				if portNum, convErr := strconv.Atoi(p); convErr == nil && portNum > 0 && portNum <= 65535 {
					epPort = uint16(portNum)
				}
			} else {
				epHost = peer.Endpoint.Host
			}
		}
	}

	v4 := normalizeCIDR(parsed.Config.Interface.Addresses.V4, "/32")
	if v4 == "" {
		v4 = "172.16.0.2/32"
	}
	v6 := normalizeCIDR(parsed.Config.Interface.Addresses.V6, "/128")

	return &Account{
		AccountID:     parsed.ID,
		AccessToken:   parsed.Token,
		LicenseKey:    parsed.Account.License,
		PrivateKey:    privKey,
		PublicKey:     pubKey,
		PeerPublicKey: peerPub,
		ClientID:      parsed.Config.ClientID,
		Reserved:      reserved,
		IPv4:          v4,
		IPv6:          v6,
		EndpointHost:  epHost,
		EndpointPort:  epPort,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// EnsureAccount loads an existing encrypted WARP account, or automatically registers and stores one.
// Returns (account, newlyRegistered, error).
func EnsureAccount(ctx context.Context, store KeyStore, reg *Registrar) (*Account, bool, error) {
	if store != nil {
		acc, err := store.Load()
		if err == nil && acc != nil && acc.PrivateKey != "" {
			return acc, false, nil
		}
		if err != nil && !errors.Is(err, ErrAccountNotFound) {
			return nil, false, err
		}
	}
	if reg == nil {
		reg = NewRegistrar()
	}
	acc, err := reg.Register(ctx)
	if err != nil {
		return nil, false, err
	}
	if store != nil {
		if err := store.Save(acc); err != nil {
			return nil, false, err
		}
	}
	return acc, true, nil
}

func normalizeCIDR(addr string, defaultMask string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, "/") {
		return trimmed
	}
	return trimmed + defaultMask
}
