param(
    [string]$Version = "v1.0.1",
    [switch]$SkipCore,
    [switch]$SkipAndroid
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$DistDir = Join-Path $RepoRoot "dist"
$StageRoot = Join-Path $DistDir "VPangN-$Version"
$WinStage = Join-Path $StageRoot "Windows-x64"
$AndroidStage = Join-Path $StageRoot "Android"
$ZipPath = Join-Path $DistDir "VPangN-$Version.zip"

$GoExe = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $GoExe) { $GoExe = "C:\Program Files\Go\bin\go.exe" }

Write-Output "=== VPangN（唯鵬鵬）Release Builder ($Version) ==="

if (Test-Path $StageRoot) { Remove-Item -Recurse -Force $StageRoot }
if (Test-Path $ZipPath) { Remove-Item -Force $ZipPath }
New-Item -ItemType Directory -Force -Path $WinStage, $AndroidStage | Out-Null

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

# 2. Publish Windows Native App + Self-Contained Single-File Service Installer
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

# Place single-file self-contained VPangN.Service.exe & Release vpangn-core.exe inside CoreBin/
$WinCoreBin = Join-Path $WinStage "CoreBin"
New-Item -ItemType Directory -Force -Path $WinCoreBin | Out-Null
Copy-Item -Force (Join-Path $RepoRoot "windows\VPangN.App\CoreBin\vpangn-core.exe") (Join-Path $WinCoreBin "vpangn-core.exe")
Copy-Item -Force (Join-Path $SvcOut "VPangN.Service.exe") (Join-Path $WinCoreBin "VPangN.Service.exe")
# Clean any loose debug symbols (.pdb) from portable Release package
Get-ChildItem -Path $WinStage -Recurse -Filter "*.pdb" | Remove-Item -Force -ErrorAction SilentlyContinue
Remove-Item -Recurse -Force $SvcOut -ErrorAction SilentlyContinue

# 3. Build Android Native APK
if (-not $SkipAndroid) {
    Write-Output "[3/4] Building Android Native APK..."
    Push-Location (Join-Path $RepoRoot "android")
    try {
        & .\gradlew.bat :app:testDebugUnitTest :app:assembleDebug --no-daemon
        if ($LASTEXITCODE -ne 0) { throw "Android Gradle build/test failed" }
    } finally {
        Pop-Location
    }
    Copy-Item -Force `
        (Join-Path $RepoRoot "android\app\build\outputs\apk\debug\app-debug.apk") `
        (Join-Path $AndroidStage "VPangN-$Version-android.apk")
}

# 4. Write Quickstart Guide & Create Release ZIP
Write-Output "[4/4] Packaging $ZipPath..."
@"
============================================================
  VPangN（唯鵬鵬）$Version — 即開即用跨平台原生發行版
============================================================

一、Windows 10 / 11 (x64) 使用方式
1. 解壓縮整個資料夾（請勿直接在壓縮檔內雙擊執行）。
2. 進入 Windows-x64\ 資料夾，雙擊啟動 VPangN.App.exe（免安裝 .NET Runtime，已內含全部依賴）。
3. 新手一鍵秒連：直接點擊首頁中央大按鈕，程式將自動向 Cloudflare WARP 註冊加密金鑰、建立安全代理通道（127.0.0.1:20808），並自動設定 Windows 系統代理，免任何手動設定即可讓瀏覽器立刻加速上網（中斷或關閉程式時會自動還原系統代理）。
4. 開啟 WinTUN 全域系統代理（推薦）：
   - 前往左側「設定與關於」→ 點擊「安裝並啟動背景服務 (UAC)」。
   - 安裝完成後，以後只需一般權限開啟 VPangN，即可一鍵開啟 WinTUN 全域通道（零洩漏 DNS 劫持 + 斷網／休眠自動重連）。
5. 匯入自訂節點與分流：
   - 「節點庫 & WARP」支援剪貼簿一鍵匯入 VLESS/REALITY/Hysteria2/TUIC/Trojan/VMess/SS/WireGuard 與訂閱連結。
   - 「VPangN Shields」提供 關閉 / 標準護盾 / 強力護盾 三段系統級去廣告（同步阻斷 QUIC UDP/443）。
   - 「三層視覺編輯器」支援卡片表單、拖曳分流畫布（含 Quantumult X 轉 .srs 與即時規則命中測試）及 JSON Schema 原始碼雙向即時同步。

二、Android 8.0+ (arm64-v8a / x86_64) 使用方式
1. 將 Android\VPangN-$Version-android.apk 傳至手機安裝（或使用 adb install）。
2. 開啟 VPangN（唯鵬鵬），點擊中央呼吸光環並同意 Android VPN 連線授權即可一鍵 WARP 秒連。
3. 可於「分應用」頁設定全部應用／黑名單繞過／白名單代理，並可於系統下拉控制中心加入「VPangN · 唯鵬鵬」Quick Settings 快速磁貼。

專案首頁與完整編譯文件請參閱 README.md。
"@ | Set-Content -Path (Join-Path $StageRoot "QUICKSTART.txt") -Encoding UTF8

Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($StageRoot, $ZipPath, [System.IO.Compression.CompressionLevel]::Optimal, $true)

Get-Item $ZipPath | Select-Object FullName, Length, LastWriteTime
Write-Output "=== Release package ready: $ZipPath ==="
