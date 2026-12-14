package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultGitHubRepo = "lbsus-sy/VPangN"
	DefaultAPIBase    = "https://api.github.com"
)

// GitHubAsset represents an individual release binary asset from GitHub Releases API.
type GitHubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest,omitempty"`
}

type githubReleaseResponse struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []GitHubAsset `json:"assets"`
}

// UpdateInfo is returned to both Windows WinUI 3 and Android Jetpack Compose UIs.
type UpdateInfo struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	Platform       string `json:"platform"`
	ReleaseName    string `json:"release_name"`
	ReleaseURL     string `json:"release_url"`
	ReleaseNotes   string `json:"release_notes"`
	PublishedAt    string `json:"published_at"`
	AssetName      string `json:"asset_name,omitempty"`
	AssetURL       string `json:"asset_url,omitempty"`
	AssetSizeBytes int64  `json:"asset_size_bytes"`
	AssetSHA256    string `json:"asset_sha256,omitempty"`
	CheckedAt      string `json:"checked_at"`
}

// CheckOptions configures a GitHub release update check.
type CheckOptions struct {
	CurrentVersion string
	Platform       string // "windows" or "android" (defaults to runtime.GOOS)
	Repo           string // defaults to DefaultGitHubRepo
	APIBase        string // defaults to DefaultAPIBase
	HTTPClient     *http.Client
	ProxyClient    *http.Client // optional fallback via live proxy when direct GitHub API fails
}

// CheckLatest dynamically queries GitHub Releases API for the latest version matching the target platform.
// Zero bytes are written to disk during version checks.
func CheckLatest(ctx context.Context, opts CheckOptions) (*UpdateInfo, error) {
	platform := strings.ToLower(strings.TrimSpace(opts.Platform))
	if platform == "" {
		platform = runtime.GOOS
	}
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		repo = DefaultGitHubRepo
	}
	apiBase := strings.TrimRight(strings.TrimSpace(opts.APIBase), "/")
	if apiBase == "" {
		apiBase = DefaultAPIBase
	}
	directClient := opts.HTTPClient
	if directClient == nil {
		directClient = &http.Client{Timeout: 12 * time.Second}
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", apiBase, repo)
	rel, err := fetchRelease(ctx, endpoint, opts.CurrentVersion, directClient)
	if err != nil && opts.ProxyClient != nil {
		if proxyRel, pErr := fetchRelease(ctx, endpoint, opts.CurrentVersion, opts.ProxyClient); pErr == nil {
			rel = proxyRel
			err = nil
		}
	}
	if err != nil {
		return nil, err
	}

	latestClean := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	currentClean := strings.TrimPrefix(strings.TrimSpace(opts.CurrentVersion), "v")
	hasUpdate := CompareSemVer(latestClean, currentClean) > 0

	info := &UpdateInfo{
		CurrentVersion: currentClean,
		LatestVersion:  latestClean,
		HasUpdate:      hasUpdate,
		Platform:       platform,
		ReleaseName:    rel.Name,
		ReleaseURL:     rel.HTMLURL,
		ReleaseNotes:   strings.TrimSpace(rel.Body),
		PublishedAt:    rel.PublishedAt,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}

	if asset := SelectPlatformAsset(rel.Assets, platform); asset != nil {
		info.AssetName = asset.Name
		info.AssetURL = asset.BrowserDownloadURL
		info.AssetSizeBytes = asset.Size
		info.AssetSHA256 = extractSHA256Digest(asset.Digest)
	}
	return info, nil
}

func fetchRelease(ctx context.Context, endpoint, currentVersion string, client *http.Client) (*githubReleaseResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", fmt.Sprintf("VPangN-Updater/%s", strings.TrimPrefix(currentVersion, "v")))

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rel githubReleaseResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode GitHub release: %w", err)
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("GitHub release missing tag_name")
	}
	return &rel, nil
}

// SelectPlatformAsset picks ONLY the single asset belonging to the requested OS
// (Windows gets ONLY windows-x64.zip; Android gets ONLY android.apk — never wasting bandwidth or disk!).
func SelectPlatformAsset(assets []GitHubAsset, targetOS string) *GitHubAsset {
	osLower := strings.ToLower(strings.TrimSpace(targetOS))
	if osLower == "windows" {
		for i := range assets {
			lower := strings.ToLower(assets[i].Name)
			if strings.HasSuffix(lower, "-windows-x64.zip") {
				return &assets[i]
			}
		}
		for i := range assets {
			lower := strings.ToLower(assets[i].Name)
			if strings.HasSuffix(lower, ".zip") && strings.Contains(lower, "win") {
				return &assets[i]
			}
		}
		return nil
	}

	if osLower == "android" {
		for i := range assets {
			lower := strings.ToLower(assets[i].Name)
			if strings.HasSuffix(lower, "-android.apk") {
				return &assets[i]
			}
		}
		for i := range assets {
			lower := strings.ToLower(assets[i].Name)
			if strings.HasSuffix(lower, ".apk") {
				return &assets[i]
			}
		}
		return nil
	}
	return nil
}

func extractSHA256Digest(digest string) string {
	d := strings.TrimSpace(strings.ToLower(digest))
	if strings.HasPrefix(d, "sha256:") {
		return strings.TrimPrefix(d, "sha256:")
	}
	if len(d) == 64 {
		return d
	}
	return ""
}

// CompareSemVer compares two semantic version strings (e.g. "v1.4.0" vs "1.3.1").
// Returns +1 if a > b, -1 if a < b, 0 if equal.
func CompareSemVer(a, b string) int {
	pa := parseSemVer(a)
	pb := parseSemVer(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemVer(raw string) [3]int {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		if v, err := strconv.Atoi(strings.TrimSpace(parts[i])); err == nil && v >= 0 {
			out[i] = v
		}
	}
	return out
}

// DownloadAndVerify streams an update artifact to destPath via an atomic .part file while computing SHA-256.
// If any error, cancellation, or checksum mismatch occurs, the temporary .part file is immediately deleted
// so zero storage space is ever leaked!
func DownloadAndVerify(
	ctx context.Context,
	assetURL string,
	destPath string,
	expectedSHA256 string,
	client *http.Client,
	onProgress func(downloaded, total int64),
) (int64, string, error) {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return 0, "", err
	}

	partPath := destPath + ".part"
	_ = os.Remove(partPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "VPangN-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, "", err
	}

	cleanupOnErr := func() {
		_ = f.Close()
		_ = os.Remove(partPath)
	}

	hasher := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				cleanupOnErr()
				return 0, "", wErr
			}
			_, _ = hasher.Write(buf[:n])
			downloaded += int64(n)
			if onProgress != nil {
				onProgress(downloaded, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			cleanupOnErr()
			return 0, "", readErr
		}
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(partPath)
		return 0, "", err
	}

	actualHash := hex.EncodeToString(hasher.Sum(nil))
	expected := extractSHA256Digest(expectedSHA256)
	if expected != "" && !strings.EqualFold(actualHash, expected) {
		_ = os.Remove(partPath)
		return 0, actualHash, fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, actualHash)
	}

	_ = os.Remove(destPath)
	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return 0, actualHash, err
	}
	return downloaded, actualHash, nil
}

// CleanupOrphanCacheFiles removes orphaned per-PID fallback cache-*.db files, aborted *.part downloads,
// and leftover update staging directories inside dataDir to guarantee zero storage bloat over time.
func CleanupOrphanCacheFiles(dataDir string) (int, int64) {
	if strings.TrimSpace(dataDir) == "" {
		return 0, 0
	}
	removed := 0
	var freed int64
	myFallback := fmt.Sprintf("cache-%d.db", os.Getpid())

	removeEntry := func(p string) {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			sz := info.Size()
			if os.Remove(p) == nil {
				removed++
				freed += sz
			}
		}
	}

	// 1. Prune stale cache-<oldPid>.db files from previous runs (never touch main cache.db or our own PID fallback)
	if matches, err := filepath.Glob(filepath.Join(dataDir, "cache-*.db*")); err == nil {
		for _, m := range matches {
			if strings.HasPrefix(filepath.Base(m), myFallback) {
				continue
			}
			removeEntry(m)
		}
	}

	// 2. Prune any leftover downloaded update packages / .part files inside <dataDir>/updates
	updatesDir := filepath.Join(dataDir, "updates")
	if entries, err := os.ReadDir(updatesDir); err == nil {
		for _, e := range entries {
			p := filepath.Join(updatesDir, e.Name())
			if info, err := e.Info(); err == nil && !info.IsDir() {
				freed += info.Size()
			}
			if os.RemoveAll(p) == nil {
				removed++
			}
		}
		_ = os.Remove(updatesDir)
	}

	return removed, freed
}
