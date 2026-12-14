# VPangN（唯鵬鵬）

> **跨平台原生現代化代理與隱私保護客戶端**  
> **Go 共享核心中樞（`sing-box` + 內建 WARP + Quantumult X `.srs` + VPangN Shields） × Windows WinUI 3 Fluent 2 × Android Jetpack Compose Material 3**

---

## 核心亮點

- **極簡上手、一鍵 WARP 秒連與即時狀態**：內建開箱即用的 **Cloudflare WARP**（自動註冊 WireGuard 金鑰、DPAPI / AES-256-GCM 加密儲存、MTU 1280 與 IPv4 優先 DNS 調校、**真實 WireGuard 實連測速驗證 `warp=on`**），主頁連線後直接顯示 **即時上下行速率 + 真連接延遲（支援手動刷新 + 每 60 秒自動刷新）**，Windows 免管理員權限即可自動以標準 WinINet 格式（`127.0.0.1:20808`）設定系統代理，並內建一鍵 **「檢測出口 IP / WARP 狀態」**。
- **極簡設定檔切換與雙欄節點卡**：主頁僅呈現清爽的頂層設定檔卡片（WARP / 各訂閱自動最快 / 手動節點 / 鏈式落地 / 直連），連線模式按鈕即時驅動實際出口切換；點進「代理節點」呈現 **雙欄節點網格**，支援 **Base64 / URI / Clash YAML / sing-box JSON** 訂閱與完整相容 **Cloudflare CDN / Railway VLESS+WS (`?ed=2048` / SNI↔Host / `http/1.1` ALPN)**，點擊任一卡片即可毫秒不斷流熱切換。
- **全套節點測速與管理工具**：支援 **TCPing**、**真連接延遲（sing-box Real Delay / URLTest，完整支援 VLESS+WS / Hysteria2 / TUIC / WireGuard / REALITY）**、**真實下載測速（MB/s）**、按延遲／速度排序、一鍵去重、移除無效逾時節點，以及 **分享連結與 QR 碼生成**。
- **動態偵測版本更新（零空間浪費設計）**：Go 共享核心直接查詢 GitHub Releases API 並驗證 SHA-256，Windows 端採用 **原位覆蓋 + 過時元件清理 + 自我刪除暫存腳本**，Android 端透過 `FileProvider` 下載至 `cacheDir/updates` 並於下次啟動自動清除 APK，絕不浪費任何硬碟或手機儲存空間。
- **路由模式、零卡頓診斷日誌與崩潰保護**：雙端同步支援 **規則分流 / 全域代理 / 直連模式** 快速切換、節流零卡頓即時 `sing-box` 核心日誌與活躍連線監控；內建 **程式退出／崩潰自動斷開 VPN 守護機制**（可於設定自訂開關）與 **「一鍵清除快取並修復連線異常」**。
- **超順暢毫秒不斷流熱切換**：透過 `sing-box` Selector / URLTest 策略組熱切換節點，**絕不重啟 TUN 網卡**；支援一鍵開關 **「自訂節點 + WARP 落地（Chain/Detour）」**。
- **Quantumult X 風格分流引擎**：內建規則轉換器，將 Quantumult X 規則編譯為低記憶體佔用的 `.srs` 規則集，內建五大視覺化策略組卡片。
- **VPangN Shields（Brave 等級系統級去廣告護盾）**：內建 **AdGuard DNS Filter + OISD + HaGeZi Multi PRO / PRO++** 多重 `.srs` 規則庫（支援直連與透過代理通道自動同步，累計數十萬條廣告與追蹤器規則），提供 **關閉 / 標準護盾 / 強力護盾** 三段切換，在 DNS 與 Route 層阻斷廣告域名與 `UDP/443 (QUIC)` 繞過，即時推送「今日已攔截廣告數」與「預估節省流量」。
- **三層雙向即時同步視覺編輯器**：節點表單、拖曳分流畫布（含規則命中測試）與 JSON Schema 原始碼雙向即時同步。
- **雙端純原生現代化質感（100% 功能對齊）**：
  - **Windows（WinUI 3 / Fluent 2）**：Mica 雲母磨砂材質、**點擊關閉縮小至系統匣不斷線**、開機自啟、系統匣完整快速切換（路由模式／系統代理／WinTUN／訂閱節點／護盾）、背景提權服務（`VPangNCoreService` + 零 TCP Named Pipe + 內嵌 WinTUN + DNS 零洩漏 + 斷網休眠自動重連）。
  - **Android（Jetpack Compose / Material 3）**：與 Windows **100% 完整功能同步**（訂閱分組、自動最快、TCPing／真延遲／下載測速、QR 分享、路由模式、日誌與活動連線診斷），外加 Dynamic Color 動態取色、原生 `VpnService`（`tunFd` + `protect(fd)`）、分應用代理（Per-App VPN）、Quick Settings 快速磁貼與常駐通知欄即時速率。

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

前往本倉庫右側 **Releases**，依平台分別下載最新獨立發行檔（Windows `.zip` 與 Android `.apk` 已完全分離）：
- **Windows 10 / 11 (x64)**：`VPangN-v1.4.0-windows-x64.zip`（免安裝綠色版，內含全部執行依賴）
- **Android 8.0+ (arm64-v8a / x86_64)**：`VPangN-v1.4.0-android.apk`（手機直接安裝）

### Windows 10 / 11（x64）
1. 完整解壓縮 `VPangN-v1.4.0-windows-x64.zip`，雙擊 **`VPangN.App.exe`**（無需管理員權限即可連線）。
2. **新手一鍵秒連與即時延遲**：點擊首頁中央按鈕，自動註冊 Cloudflare WARP 並以標準 WinINet 格式設定 Windows 系統代理（`127.0.0.1:20808`）；連線後首頁直接顯示即時上下行速率與 **真連接延遲（支援手動刷新 + 每 60 秒自動刷新）**。
3. **訂閱分組與雙欄節點網格**：前往 **「代理節點與訂閱」** 匯入訂閱（自動支援 Base64 / URI / Clash YAML / sing-box JSON，完整相容 Cloudflare CDN / Railway VLESS+WS `?ed=2048` 節點），支援 **TCPing、真連接延遲、真實下載測速 (MB/s)、排序、去重、清除無效節點與 QR 碼分享**。
4. **系統匣常駐、崩潰自動保護與清除快取**：按關閉鍵（X）縮小至右下角系統匣不斷線；右鍵系統匣選擇 **「退出 VPangN（唯鵬鵬）」** 立即優雅退出並自動還原系統代理；亦可於 **「設定與關於」** 調整退出行為或一鍵 **「清除快取並修復」**。
5. **開啟 WinTUN 全域通道（進階推薦）**：於 **「設定與關於」** 點擊 **「安裝並啟動背景服務 (UAC)」**，即可透過零 TCP Named Pipe 一鍵開啟 WinTUN 全域接管與 DNS 防洩漏。

### Android 8.0+（arm64-v8a / x86_64）
1. 直接下載 **`VPangN-v1.4.0-android.apk`** 安裝至手機（或透過 `adb install VPangN-v1.4.0-android.apk`）。
2. 開啟 **VPangN（唯鵬鵬）**，點擊中央呼吸光環並同意 Android VPN 權限，即可一鍵開啟內建 WARP 與系統級去廣告，並享有與 Windows 端 **100% 一致** 的設定檔與雙欄節點網格、主頁即時速率 + 真連接延遲（手動刷新 + 每 60 秒自動刷新）、TCPing／真連接延遲／下載測速、QR 碼分享、路由模式切換、出口 IP 檢測、即時日誌與清除快取功能。
3. **Android 專屬功能**：分應用代理（全部／黑名單／白名單，自動排除自身防迴圈）、Quick Settings 快速磁貼、常駐通知欄即時速率與動態取色。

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

### 5. 一鍵打包分離式 Release（獨立 Windows ZIP + 獨立 Android APK）
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build_release.ps1 -Version v1.4.0
# 產出：
#   dist\VPangN-v1.4.0-windows-x64.zip
#   dist\VPangN-v1.4.0-android.apk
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
