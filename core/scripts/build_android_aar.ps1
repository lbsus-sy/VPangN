param(
    [string]$Targets = "android/arm64,android/amd64",
    [int]$AndroidAPI = 26,
    [string]$OutAar = "..\android\app\libs\libbox.aar"
)

$ErrorActionPreference = "Stop"

$GoExe = "C:\Program Files\Go\bin\go.exe"
$GoPath = (& $GoExe env GOPATH).Trim()
$GoBin = Join-Path $GoPath "bin"
$Gomobile = Join-Path $GoBin "gomobile.exe"

if (-not (Test-Path $Gomobile)) {
    throw "gomobile.exe not found at $Gomobile. Install via: go install github.com/sagernet/gomobile/cmd/gomobile@v0.1.12"
}

if (-not $env:ANDROID_HOME) {
    $defaultSdk = Join-Path $env:LOCALAPPDATA "Android\Sdk"
    if (Test-Path $defaultSdk) { $env:ANDROID_HOME = $defaultSdk }
}
if (-not $env:ANDROID_HOME) {
    throw "ANDROID_HOME is not set and default SDK path was not found."
}
$env:ANDROID_SDK_ROOT = $env:ANDROID_HOME

if (-not $env:ANDROID_NDK_HOME) {
    $ndkDir = Get-ChildItem (Join-Path $env:ANDROID_HOME "ndk") -Directory -ErrorAction SilentlyContinue | Sort-Object Name -Descending | Select-Object -First 1
    if ($ndkDir) { $env:ANDROID_NDK_HOME = $ndkDir.FullName }
}
if (-not $env:ANDROID_NDK_HOME) {
    throw "Android NDK not found under $env:ANDROID_HOME\ndk"
}

$env:PATH = "C:\Program Files\Go\bin;$GoBin;$env:PATH"

$CoreRoot = Split-Path -Parent $PSScriptRoot
Push-Location $CoreRoot
try {
    $FullOut = [System.IO.Path]::GetFullPath((Join-Path $CoreRoot $OutAar))
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $FullOut) | Out-Null

    Write-Output "Building VPangN libbox.aar..."
    Write-Output "  Targets     : $Targets"
    Write-Output "  Android API : $AndroidAPI"
    Write-Output "  ANDROID_HOME: $env:ANDROID_HOME"
    Write-Output "  NDK         : $env:ANDROID_NDK_HOME"
    Write-Output "  Output      : $FullOut"

    & $Gomobile bind `
        -v `
        -o $FullOut `
        -target $Targets `
        -androidapi $AndroidAPI `
        "-javapkg=io.vpangn" `
        "-libname=box" `
        -trimpath `
        -ldflags "-s -w -buildid=" `
        -tags "with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api" `
        ./libbox

    if ($LASTEXITCODE -ne 0) {
        throw "gomobile bind failed with exit code $LASTEXITCODE"
    }

    Get-Item $FullOut | Select-Object FullName, Length, LastWriteTime
}
finally {
    Pop-Location
}
