package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareSemVer(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.4.0", "1.3.1", 1},
		{"1.3.1", "v1.3.1", 0},
		{"1.3.0", "1.3.1", -1},
		{"v2.0.0", "v1.99.99", 1},
		{"1.4.0-rc1", "1.4.0", 0},
	}
	for _, tc := range cases {
		if got := CompareSemVer(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareSemVer(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckLatestSelectsExactPlatformAssetAndParsesSHA256(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/lbsus-sy/VPangN/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(githubReleaseResponse{
			TagName:     "v1.5.0",
			Name:        "VPangN（唯鵬鵬）v1.5.0",
			Body:        "全新自動更新與穩定性優化",
			HTMLURL:     "https://github.com/lbsus-sy/VPangN/releases/tag/v1.5.0",
			PublishedAt: "2026-12-15T00:00:00Z",
			Assets: []GitHubAsset{
				{
					Name:               "VPangN-v1.5.0-windows-x64.zip",
					Size:               116000000,
					BrowserDownloadURL: "https://example.invalid/VPangN-v1.5.0-windows-x64.zip",
					Digest:             "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				},
				{
					Name:               "VPangN-v1.5.0-android.apk",
					Size:               54000000,
					BrowserDownloadURL: "https://example.invalid/VPangN-v1.5.0-android.apk",
					Digest:             "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
				},
			},
		})
	}))
	defer srv.Close()

	winInfo, err := CheckLatest(context.Background(), CheckOptions{
		CurrentVersion: "1.4.0",
		Platform:       "windows",
		APIBase:        srv.URL,
		HTTPClient:     srv.Client(),
	})
	if err != nil {
		t.Fatalf("CheckLatest windows failed: %v", err)
	}
	if !winInfo.HasUpdate || winInfo.LatestVersion != "1.5.0" || winInfo.AssetName != "VPangN-v1.5.0-windows-x64.zip" {
		t.Fatalf("unexpected windows update info: %+v", winInfo)
	}
	if winInfo.AssetSHA256 != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected windows sha256: %q", winInfo.AssetSHA256)
	}

	apkInfo, err := CheckLatest(context.Background(), CheckOptions{
		CurrentVersion: "1.5.0",
		Platform:       "android",
		APIBase:        srv.URL,
		HTTPClient:     srv.Client(),
	})
	if err != nil {
		t.Fatalf("CheckLatest android failed: %v", err)
	}
	if apkInfo.HasUpdate || apkInfo.AssetName != "VPangN-v1.5.0-android.apk" {
		t.Fatalf("expected HasUpdate=false & android apk asset, got %+v", apkInfo)
	}
}

func TestDownloadAndVerifyZeroWasteOnMismatch(t *testing.T) {
	payload := []byte("VPangN verified release payload bytes")
	sum := sha256.Sum256(payload)
	validHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	goodDest := filepath.Join(dir, "good.bin")
	n, gotHash, err := DownloadAndVerify(context.Background(), srv.URL+"/file", goodDest, "sha256:"+validHex, srv.Client(), nil)
	if err != nil || n != int64(len(payload)) || gotHash != validHex {
		t.Fatalf("expected valid download, got n=%d hash=%q err=%v", n, gotHash, err)
	}

	// Mismatched SHA-256 MUST fail and delete temporary .part file leaving zero disk waste!
	badDest := filepath.Join(dir, "bad.bin")
	_, _, err = DownloadAndVerify(context.Background(), srv.URL+"/file", badDest, "sha256:0000000000000000000000000000000000000000000000000000000000000000", srv.Client(), nil)
	if err == nil {
		t.Fatalf("expected SHA-256 mismatch error")
	}
	if _, statErr := os.Stat(badDest); !os.IsNotExist(statErr) {
		t.Fatalf("expected bad destination not created")
	}
	if _, statErr := os.Stat(badDest + ".part"); !os.IsNotExist(statErr) {
		t.Fatalf("expected .part temp file deleted on mismatch (zero storage waste)")
	}
}

func TestCleanupOrphanCacheFilesPreservesMainCacheDB(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "cache.db"), make([]byte, 1024), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "cache-99999.db"), make([]byte, 4096), 0o600)
	_ = os.MkdirAll(filepath.Join(dir, "updates"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "updates", "old.apk"), make([]byte, 8192), 0o600)

	removed, freed := CleanupOrphanCacheFiles(dir)
	if removed < 2 || freed < 12288 {
		t.Fatalf("expected >=2 files removed & >=12288 bytes freed, got removed=%d freed=%d", removed, freed)
	}
	if _, err := os.Stat(filepath.Join(dir, "cache.db")); err != nil {
		t.Fatalf("main cache.db should be preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cache-99999.db")); !os.IsNotExist(err) {
		t.Fatalf("stale cache-99999.db should be pruned")
	}
}
