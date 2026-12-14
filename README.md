# VPangN（唯鵬鵬）

> **跨平台原生現代化代理與隱私保護客戶端**  
> **Go 共享核心中樞（`sing-box` + 內建 WARP + Quantumult X `.srs` + VPangN Shields） × Windows WinUI 3 Fluent 2 × Android Jetpack Compose Material 3**

---

## 核心亮點

- **極簡上手、一鍵秒連**：內建開箱即用的 **Cloudflare WARP**（首次啟動自動註冊 WireGuard 金鑰並以 Windows DPAPI / AES-256-GCM 加密儲存、內建 Anycast 端點延遲掃描），按下主畫面的大按鈕即可安全連網。
- **超順暢毫秒不斷流熱切換**：透過 `sing-box` Selector / Clash 控制介面熱切換節點（實測 ~1.5 ms），**絕不重啟 TUN 網卡**。
- **智能容災與鏈式落地**：支援將自訂節點加入 `urltest` 自動測速容災組（斷線無縫回退 WARP），並提供一鍵開關 **「自訂節點 + WARP 落地（Chain/Detour）」**。
- **Quantumult X 風格分流引擎**：內建規則轉換器，直接將 Quantumult X 規則（`HOST`、`HOST-SUFFIX`、`HOST-KEYWORD`、`IP-CIDR`、`IP6-CIDR`、`GEOIP`）編譯為低記憶體佔用的 `sing-box` 二進位 `.srs` 規則集；內建五大視覺化策略組卡片（AI 服務、串流媒體、港台日韓加速、廣告攔截、區網直連）。
- **VPangN Shields（Brave 風格系統級去廣告）**：提供 **關閉 / 標準護盾（預設）/ 強力護盾** 三段切換，在 DNS 與 Route 層自動載入 AdGuard DNS / OISD / EasyList `.srs`，並同步阻斷廣告域名之 `UDP/443 (QUIC)` 防止 App 繞過，即時推送「今日已攔截廣告數」與「預估節省流量」至儀表板。
- **三層雙向即時同步視覺編輯器**：
  1. **節點表單模式**：分組卡片（基本位址、TCP/WS/gRPC/XHTTP 傳輸層、TLS/REALITY 指紋）＋即時校驗與連通性測試。
  2. **分流畫布模式**：視覺化拖曳／排序分流順序＋內建即時規則命中測試欄（輸入網址秒查命中規則與出口）。
  3. **專業 JSON 原始碼模式**：支援 JSON Schema 自動補全、語法高亮與錯誤標紅，與圖形介面雙向即時同步。
- **雙端純原生現代化質感**：
  - **Windows（WinUI 3 / Fluent 2）**：Mica 雲母磨砂材質、深淺色自動跟隨、即時上下行平滑貝茲曲線圖、系統匣快速切換、背景提權系統服務（`VPangNCoreService` + 零 TCP Windows Named Pipe + 內嵌 WinTUN + DNS 零洩漏防禦 + 斷網休眠自動重連）。
  - **Android（Jetpack Compose / Material 3）**：Android 12+ Dynamic Color 動態取色、原生 `VpnService`（`tunFd` + `protect(fd)`）、分應用代理（Per-App VPN）、Quick Settings 快速設定磁貼與常駐通知欄即時速率顯示。

---

## 介面預覽（Windows 實機截圖）

| 主儀表板（一鍵 WARP 秒連 / 速率曲線 / Shields） | 設定與 Windows 背景服務（WinTUN / DNS 零洩漏） |
| :---: | :---: |
| ![VPangN Dashboard](docs/screenshots/phase3-dashboard.png) | ![VPangN Settings & Service](docs/screenshots/phase3-settings.png) |

| 視覺化策略組卡片（毫秒熱切換） | 三層雙向視覺編輯器（表單 / 分流 / JSON） |
| :---: | :---: |
| ![VPangN Policy Groups](docs/screenshots/phase2-groups.png) | ![VPangN Editor](docs/screenshots/phase2-editor.png) |

---

## 專案架構

嚴格維持 **「Go 共享核心中樞 + 雙端純原生 UI」** 解耦設計，絕不將網路核心邏輯與 UI 程式碼混寫：

```text
VPangN/
├── core/                      # Go 共享核心層 (vpangn-core + libbox.aar)
│   ├── schema/                # VPangNConfig 統一設定 Schema、校驗器與 JSON Schema 產生器
│   ├── engine/                # ProxyEngine 抽象、sing-box v1.14 編譯器、Xray 預留介面、DNS 防洩漏與斷網重連
│   ├── warp/                  # Cloudflare WARP 自動註冊、DPAPI / AES-GCM 加密金鑰庫與 Anycast 掃描器
│   ├── parser/                # 主流協議 URI / 訂閱解析器、地區旗幟辨識、Quantumult X → .srs 編譯器
│   ├── shields/               # VPangN Shields 三段去廣告管理、QUIC 阻斷與即時攔截統計
│   ├── api/                   # 本地控制 API (HTTP REST / WebSocket / Windows Named Pipe 安全 IPC)
│   ├── service/               # Windows SCM 背景服務生命週期與電源休眠喚醒監聽
│   ├── libbox/                # gomobile Android 橋接層（編譯為 libbox.aar）
│   └── cmd/vpangn-core/       # 獨立核心執行檔入口
├── windows/                   # Windows 原生端 (C# / .NET 9 / WinUI 3 / Windows App SDK 1.7)
│   ├── VPangN.CoreClient/     # 強型別 API Client、Named Pipe 雙通道協調器、雙向設定中樞與 ViewModel
│   ├── VPangN.App/            # WinUI 3 Fluent 2 原生介面與系統匣
│   ├── VPangN.Service/        # Windows 背景提權服務安裝／管理輔助程式 (VPangN.Service.exe)
│   └── VPangN.Tests/          # xUnit 單元與跨語言 Named Pipe 聯調測試
├── android/                   # Android 原生端 (Kotlin / Jetpack Compose / Material 3 / VpnService)
│   └── app/                   # VpnService、Per-App VPN、Quick Settings Tile、常駐通知欄與 Compose 頁面
├── scripts/                   # 一鍵發行打包腳本 (build_release.ps1)
└── docs/                      # 架構文件、JSON Schema 與各階段測試驗收報告
```

---

## 快速使用指南（下載即用）

前往本倉庫右側 **Releases** 下載最新發行壓縮包 **`VPangN-v1.0.0.zip`**，解壓縮即可直接使用（免安裝任何額外執行環境）：

### Windows 10 / 11（x64）
1. 解壓縮 `VPangN-v1.0.0.zip`，進入 `Windows-x64\` 目錄並雙擊 **`VPangN.App.exe`**。
2. **新手一鍵秒連**：直接點擊首頁中央按鈕，即可透過內建 Cloudflare WARP 建立加密通道（使用者模式本地 Mixed HTTP/SOCKS5 代理位於 `127.0.0.1:20808`）。
3. **開啟 WinTUN 全域通道（推薦）**：
   - 進入左側 **「設定與關於」** → 點擊 **「安裝並啟動背景服務 (UAC)」**。
   - 安裝 `VPangNCoreService` 後，介面會自動透過安全 Windows Named Pipe（`\\.\pipe\vpangn-core`，零 TCP 端口）與服務連線，日後以一般權限開啟即可一鍵切換 WinTUN 全域接管、StrictRoute DNS 零洩漏防禦與斷網自動重連。
4. **匯入自訂節點**：前往 **「節點庫 & WARP」**，支援從剪貼簿或訂閱連結匯入 `VLESS (REALITY)`、`VMess`、`Trojan`、`Shadowsocks`、`Hysteria2`、`TUIC`、`WireGuard`，點選即可毫秒不斷流熱切換。
5. **去廣告護盾與分流編輯**：於 **「VPangN Shields」** 切換三段去廣告強度；於 **「三層視覺編輯器」** 編輯節點、貼上 Quantumult X 規則轉 `.srs`、即時測試網址分流命中或直接編輯 JSON 原始碼。

### Android 8.0+（arm64-v8a / x86_64）
1. 從壓縮包 `Android\` 目錄取得 **`VPangN-v1.0.0-android.apk`** 並安裝至手機（或透過 `adb install VPangN-v1.0.0-android.apk`）。
2. 開啟 **VPangN（唯鵬鵬）**，點擊中央呼吸光環並同意 Android VPN 權限，即可一鍵開啟內建 WARP 與 Shields 系統級去廣告。
3. **進階功能**：
   - **分應用代理**：於底部 **「分應用」** 切換「全部應用 / 黑名單繞過 / 白名單代理」（系統自動排除 VPangN 本身以杜絕迴圈）。
   - **Quick Settings 快速磁貼**：下拉 Android 系統控制中心編輯磁貼，加入 **「VPangN · 唯鵬鵬」** 即可免開啟 App 一鍵開關。
   - **常駐通知欄速率**：連線期間於通知欄即時顯示下行／上行速率與今日已攔截廣告數。

---

## 從原始碼編譯指南

### 1. 環境需求
- **Go**：`1.26+`（專案驗證環境 `go1.27.4`）
- **Windows 端**：`.NET 9 SDK` + Windows 10/11 SDK (`10.0.26100`)
- **Android 端**：`JDK 17 / 21`、Android SDK (`platforms;android-35`, `build-tools;35.0.0`)、Android NDK (`27.2.12479018`) 與 `sagernet/gomobile`：
  ```powershell
  go install github.com/sagernet/gomobile/cmd/gomobile@v0.1.12
  go install github.com/sagernet/gomobile/cmd/gobind@v0.1.12
  gomobile init
  ```

### 2. 編譯與測試 Go 共享核心（`core/`）
```powershell
# 執行 Go 靜態檢查與全部競態測試 (-race)
go -C core vet -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" ./...
go -C core test -race -count=1 -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" ./...

# 編譯 Windows 精簡核心執行檔
$env:CGO_ENABLED = "0"
go -C core build -trimpath -ldflags "-s -w -buildid=" `
  -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" `
  -o ..\windows\VPangN.App\CoreBin\vpangn-core.exe ./cmd/vpangn-core
```

### 3. 編譯與測試 Windows 原生端（`windows/`）
```powershell
# 編譯背景系統服務管理器
dotnet build windows\VPangN.Service\VPangN.Service.csproj -c Release

# 編譯 WinUI 3 桌面主程式 (x64)
dotnet build windows\VPangN.App\VPangN.App.csproj -c Release -p:Platform=x64

# 執行單元測試與真實 C# ↔ Go Named Pipe 跨語言聯調測試
dotnet test windows\VPangN.Tests\VPangN.Tests.csproj --verbosity normal
```

### 4. 編譯 Android `libbox.aar` 與 APK（`android/`）
```powershell
# 1) 透過 gomobile 將 Go 核心編譯為 android/app/libs/libbox.aar (arm64-v8a + x86_64)
powershell -ExecutionPolicy Bypass -File .\core\scripts\build_android_aar.ps1

# 2) 執行 Android 單元測試並產出 app-debug.apk
cd android
.\gradlew.bat :app:testDebugUnitTest :app:assembleDebug
# 產出路徑：android\app\build\outputs\apk\debug\app-debug.apk
```

### 5. 一鍵打包完整 Release ZIP（Windows 綠色版 + Android APK）
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build_release.ps1 -Version v1.0.0
# 產出：dist\VPangN-v1.0.0.zip
```

---

## 技術文件與驗收報告
- [系統架構與統一 Schema 設計](docs/architecture.md) · [JSON Schema](docs/vpangn.schema.json)
- [Phase 1 測試與驗收報告（Go 核心中樞）](docs/phase1-report.md)
- [Phase 2 測試與驗收報告（Windows WinUI 3 與編輯器）](docs/phase2-report.md)
- [Phase 3 測試與驗收報告（Windows 系統服務與 WinTUN）](docs/phase3-report.md)
- [Phase 4 測試與驗收報告（Android Jetpack Compose 與 `libbox.aar`）](docs/phase4-report.md)

---

<p align="center">
  <strong>VPangN · 唯鵬鵬</strong> — 極簡一鍵秒連，老手級無限擴充
</p>
