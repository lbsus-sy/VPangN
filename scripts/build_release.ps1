param(
    [string]$Version = "v1.3.0",
    [switch]$SkipCore,
    [switch]$SkipAndroid
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$DistDir = Join-Path $RepoRoot "dist"
$WinStage = Join-Path $DistDir "VPangN-$Version-windows-x64"
$WinZipPath = Join-Path $DistDir "VPangN-$Version-windows-x64.zip"
$AndroidApkPath = Join-Path $DistDir "VPangN-$Version-android.apk"

$GoExe = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $GoExe) { $GoExe = "C:\Program Files\Go\bin\go.exe" }

Write-Output "=== VPangN（唯鵬鵬）Split Release Builder ($Version) ==="

if (Test-Path $WinStage) { Remove-Item -Recurse -Force $WinStage }
if (Test-Path $WinZipPath) { Remove-Item -Force $WinZipPath }
if (Test-Path $AndroidApkPath) { Remove-Item -Force $AndroidApkPath }
New-Item -ItemType Directory -Force -Path $DistDir, $WinStage | Out-Null

# 1. Build Go Core (Windows x64 + Android libbox.aar)
if (-not $SkipCore) {
    Write-Output "[1/4] Building Go Core (vpangn-core.exe)..."
    $env:CGO_ENABLED = "0"
    & $GoExe -C (Join-Path $RepoRoot "core") build `
        -trimpath `
        -ldflags "-s -w -buildid=" `
        -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" `
        -o (Join-Path $RepoRoot "windows\VPangN.App\CoreBin\vpangn-core.exe") `
        ./cmd/vpangn-core
    if ($LASTEXITCODE -ne 0) { throw "Failed to build vpangn-core.exe" }

    if (-not $SkipAndroid) {
        Write-Output "[1b/4] Building Android libbox.aar via gomobile..."
        & powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $RepoRoot "core\scripts\build_android_aar.ps1") -Targets "android/arm64,android/amd64"
        if ($LASTEXITCODE -ne 0) { throw "Failed to build libbox.aar" }
    }
}

# 2. Publish Windows Native Service + Self-Contained WinUI 3 App
Write-Output "[2/4] Publishing Windows Native Service (VPangN.Service.exe)..."
$SvcOut = Join-Path $DistDir "_svc_pub"
if (Test-Path $SvcOut) { Remove-Item -Recurse -Force $SvcOut }
dotnet publish (Join-Path $RepoRoot "windows\VPangN.Service\VPangN.Service.csproj") `
    -c Release -r win-x64 --self-contained true `
    -p:PublishSingleFile=true -p:IncludeNativeLibrariesForSelfExtract=true `
    -o $SvcOut
if ($LASTEXITCODE -ne 0) { throw "Failed to publish VPangN.Service" }

Write-Output "[2b/4] Publishing Windows Native WinUI 3 App (VPangN.App)..."
dotnet publish (Join-Path $RepoRoot "windows\VPangN.App\VPangN.App.csproj") `
    -c Release -p:Platform=x64 -r win-x64 --self-contained true `
    -o $WinStage
if ($LASTEXITCODE -ne 0) { throw "Failed to publish VPangN.App" }

$WinCoreBin = Join-Path $WinStage "CoreBin"
New-Item -ItemType Directory -Force -Path $WinCoreBin | Out-Null
Copy-Item -Force (Join-Path $RepoRoot "windows\VPangN.App\CoreBin\vpangn-core.exe") (Join-Path $WinCoreBin "vpangn-core.exe")
Copy-Item -Force (Join-Path $SvcOut "VPangN.Service.exe") (Join-Path $WinCoreBin "VPangN.Service.exe")
Get-ChildItem -Path $WinStage -Recurse -Filter "*.pdb" | Remove-Item -Force -ErrorAction SilentlyContinue
Remove-Item -Recurse -Force $SvcOut -ErrorAction SilentlyContinue

# Write Windows Quickstart Guide directly inside Windows ZIP root
@"
============================================================
  VPangN（唯鵬鵬）$Version — Windows x64 原生免安裝版
============================================================

1. 請先完整解壓縮整個資料夾（勿直接在壓縮檔內雙擊執行）。
2. 雙擊啟動 VPangN.App.exe（免安裝 .NET Runtime，已內含全部依賴）。
3. 一鍵 WARP 秒連：
   - 點擊首頁中央大按鈕，自動向 Cloudflare WARP 註冊加密金鑰、啟動 sing-box 並以標準 WinINet 格式（127.0.0.1:20808）自動設定 Windows 系統代理。
   - 可於首頁點擊「檢測出口 / WARP」即時驗證真實出口 IP 與 warp=on 狀態。
4. 訂閱分組與全套節點測速：
   - 前往「代理節點與訂閱」貼上訂閱連結（支援 Base64 / URI / Clash YAML / sing-box JSON），自動依訂閱分組並建立自動挑選最快節點群組（亦可點擊任意單節點毫秒級熱切換）。
   - 支援 TCPing、真連接延遲 (URLTest)、真實下載測速 (MB/s)、排序、去重、移除無效節點與 QR 碼分享。
5. 系統匣常駐、自動斷開與快取修復：
   - 點擊視窗右上角關閉按鈕（X）會縮小至右下角系統匣常駐不斷線。
   - 右鍵系統匣圖示可快速切換路由模式（規則分流／全域代理／直連）、系統代理／WinTUN、訂閱節點與護盾；點選「退出 VPangN（唯鵬鵬）」將優雅關閉並自動還原 Windows 系統代理。
   - 預設開啟「退出／異常時自動斷開 VPN」防護；如遇任何異常可於「設定與關於」點擊「清除快取並修復」一鍵重置狀態。
6. 開啟 WinTUN 全域通道（進階推薦）：
   - 前往「設定與關於」→ 點擊「安裝並啟動背景服務 (UAC)」後，一般權限即可一鍵開啟 WinTUN 全域接管（零洩漏 DNS 劫持 + 休眠／斷網自動重連）。

Android 手機請直接於 GitHub Releases 下載獨立的 VPangN-$Version-android.apk 安裝。
"@ | Set-Content -Path (Join-Path $WinStage "QUICKSTART.txt") -Encoding UTF8

# 3. Build Standalone Android Native APK
if (-not $SkipAndroid) {
    Write-Output "[3/4] Running Android JUnit tests & building standalone APK..."
    Push-Location (Join-Path $RepoRoot "android")
    try {
        & .\gradlew.bat :app:testDebugUnitTest :app:assembleDebug --no-daemon
        if ($LASTEXITCODE -ne 0) { throw "Android Gradle build/test failed" }
    } finally {
        Pop-Location
    }
    Copy-Item -Force `
        (Join-Path $RepoRoot "android\app\build\outputs\apk\debug\app-debug.apk") `
        $AndroidApkPath
}

# 4. Package Standalone Windows ZIP (APK kept strictly separate!)
Write-Output "[4/4] Packaging standalone Windows ZIP: $WinZipPath..."
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($WinStage, $WinZipPath, [System.IO.Compression.CompressionLevel]::Optimal, $true)

Write-Output "=== Split Release Artifacts Ready ==="
Get-Item $WinZipPath | Select-Object FullName, Length, LastWriteTime
if (Test-Path $AndroidApkPath) {
    Get-Item $AndroidApkPath | Select-Object FullName, Length, LastWriteTime
}
