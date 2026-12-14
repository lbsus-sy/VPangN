package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vpangn/vpangn/core/schema"
	"github.com/vpangn/vpangn/core/warp"
)

type apiMockRT func(*http.Request) (*http.Response, error)

func (f apiMockRT) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestControlAPIConfigValidationWarpAndShieldsEndpoints(t *testing.T) {
	dir := t.TempDir()

	mockWarpReg := &warp.Registrar{
		BaseURL:    "https://warp.mock.local",
		APIVersion: warp.DefaultAPIVersion,
		HTTPClient: &http.Client{
			Transport: apiMockRT(func(r *http.Request) (*http.Response, error) {
				payload, _ := json.Marshal(map[string]any{
					"id":    "warp-acc-001",
					"token": "secret-access-token",
					"config": map[string]any{
						"client_id": base64.StdEncoding.EncodeToString([]byte{7, 8, 9}),
						"interface": map[string]any{
							"addresses": map[string]any{"v4": "172.16.0.2", "v6": "2606:4700:110::2"},
						},
						"peers": []map[string]any{
							{
								"public_key": warp.DefaultCloudflarePeerPublicKey,
								"endpoint":   map[string]any{"host": "162.159.192.1:2408"},
							},
						},
					},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(payload)),
				}, nil
			}),
		},
	}

	mockScanner := &warp.Scanner{
		Timeout:     200 * time.Millisecond,
		Concurrency: 2,
		Prober: func(ctx context.Context, ip string, port uint16) (time.Duration, error) {
			return 15 * time.Millisecond, nil
		},
	}

	srv, err := NewServer(ServerOptions{
		DataDir:       dir,
		AuthToken:     "tok",
		WarpStore:     warp.NewEncryptedFileStore(filepath.Join(dir, "warp.enc"), "secret"),
		WarpRegistrar: mockWarpReg,
		WarpScanner:   mockScanner,
	})
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	h := srv.Handler()
	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Invalid config PUT must return 422 with structured ValidationResult
	badCfg := schema.NewDefaultConfig()
	badCfg.Meta.ActiveMode = "invalid-mode"
	rec := do(http.MethodPut, "/api/v1/config", badCfg)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "meta.active_mode") {
		t.Fatalf("expected 422 with meta.active_mode error, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. WARP register endpoint must NOT leak private_key or access_token
	rec = do(http.MethodPost, "/api/v1/warp/register", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("warp/register failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "private_key") || strings.Contains(rec.Body.String(), "secret-access-token") {
		t.Fatalf("warp/register leaked sensitive key material: %s", rec.Body.String())
	}

	// 3. WARP scan endpoint applies fastest endpoint
	rec = do(http.MethodPost, "/api/v1/warp/scan", map[string]any{
		"cidrs":          []string{"162.159.192.0/24"},
		"max_candidates": 4,
		"apply_best":     true,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"latency_ms":15`) {
		t.Fatalf("warp/scan failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Shields three-tier toggle
	rec = do(http.MethodPut, "/api/v1/shields/level", map[string]any{
		"level": schema.ShieldsAggressive,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"level":"aggressive"`) {
		t.Fatalf("shields/level failed: %d %s", rec.Code, rec.Body.String())
	}
}
