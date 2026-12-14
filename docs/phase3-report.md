# VPangN（唯鵬鵬）Phase 3 測試與驗收報告

> **階段目標**：Windows 背景提權系統服務（`VPangNCoreService`）、安全 Windows Named Pipe IPC（零 TCP 暴露）、Windows DPAPI 金鑰保護、內嵌 WinTUN 全域通道、DNS 零洩漏防禦與斷網／休眠自動重連。  
> **測試日期**：2026-12-14  
> **驗證狀態**：**全數通過 ✅**

---

## 1. 交付模組與架構實作總覽

### 1.1 Go 共享核心（`core/` — 嚴格與 UI 解耦）
| 模組路徑 | 功能重點 |
|---|---|
| `core/api/ipc_windows.go` & `ipc_other.go` | 基於 `github.com/tailscale/go-winio` 實作 Windows Named Pipe（`\\.\pipe\vpangn-core`）監聽器；提權執行時套用最小權限 SDDL `D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;AU)`，僅允許 `LocalSystem`、本機系統管理員與本機已驗證用戶連線，杜絕匿名與遠端存取。 |
| `core/service/windows_service_windows.go` & `windows_service_other.go` | 實作原生 Windows SCM 服務處理器（`VPangNCoreService`），完整回應 `Start` / `Stop` / `Shutdown` / `Interrogate` 及 Windows 休眠喚醒電源事件（`PBT_APMRESUMESUSPEND` / `PBT_APMRESUMEAUTOMATIC` → 即時觸發網路堆疊恢復）。 |
| `core/warp/keystore_windows.go` & `keystore_other.go` | 實作原生 Windows DPAPI（`CryptProtectData` / `CryptUnprotectData`）WARP 金鑰保險庫，服務模式採用 `CRYPTPROTECT_LOCAL_MACHINE` 與專屬熵值（`vpangn-warp-dpapi-v1`）確保重啟後安全解密且磁碟無明文洩漏。 |
| `core/engine/dns_guard.go` & `compiler.go` | 強化 WinTUN（`sing-tun v0.9.7` 記憶體內嵌 `wintun.dll`，免外部 DLL）編譯配置：`AutoRoute` + `StrictRoute` + `DNSMode: "hijack"` + `hijack-dns` 路由規則，並提供 `AuditDNSLeakProtection()` 靜態防洩漏審計器。 |
| `core/engine/netwatch.go` & `singbox_engine.go` | 實作 `NetworkWatchdog` 物理網路介面指紋監控（排除迴環、APIPA 與 WinTUN 介面），具防抖機制並於介面切換／斷網恢復／休眠喚醒時呼叫 `sing-box` `Router.ResetNetwork()` 與 `CloseIdleConnections()`，不重啟 WinTUN 即可秒級重連，並透過 WebSocket 廣播 `network_recovery` 事件。 |
| `core/api/server.go` & `cmd/vpangn-core/main.go` | 擴充 `-service` / `-pipe` / `-dpapi` 啟動模式（服務模式預設純 Named Pipe 零 TCP 端口）；新增 `GET /api/v1/system/status`、`PUT /api/v1/system/tun`、`POST /api/v1/system/reset-network` 控制端點；重新建置 `windows/VPangN.App/CoreBin/vpangn-core.exe`（63.09 MB，`CGO_ENABLED=0`）。 |

### 1.2 Windows 原生服務管理與 WinUI 3 雙通道整合（`windows/`）
| 專案／檔案 | 功能重點 |
|---|---|
| `windows/VPangN.Service/` | 獨立提權服務安裝／管理 CLI（`VPangN.Service.exe`），支援 `status`（零權限 Win32 SCM 查詢 JSON 輸出）、`install`（設定 `LocalSystem`、`DelayedAutoStart` 與 `sc failure` 三段自動重啟恢復策略）、`start`、`stop`、`uninstall`，並已納入 `VPangN.sln` 與 `VPangN.App` 輸出目錄。 |
| `VPangN.CoreClient/Services/NamedPipeTransport.cs` | 基於 `.NET 9` `SocketsHttpHandler.ConnectCallback` + `NamedPipeClientStream`（刻意省略 `CurrentUserOnly` 以相容 `LocalSystem` 服務與一般權限 UI 跨身分通訊），原生支援 HTTP REST 與 HTTP/1.1 WebSocket 升級（`ClientWebSocket.ConnectAsync(Uri, HttpMessageInvoker)`）。 |
| `VPangN.CoreClient/Services/CoreConnectionCoordinator.cs` | 雙通道自動協調器：啟動時於 750ms 內探測 `\\.\pipe\vpangn-core`，命中即直連背景提權服務；若尚未安裝服務，自動無縫回退至 Phase 2 使用者模式子程序。 |
| `VPangN.CoreClient/Services/WindowsServiceHelper.cs` | 唯讀 Win32 SCM 狀態查詢與一鍵 UAC（`Verb = "runas"`）呼叫 `VPangN.Service.exe` 的輔助器，服務啟停後觸發 UI 無重啟熱切換至 Named Pipe。 |
| `VPangN.App/Views/DashboardPage.xaml` & `SettingsPage.xaml` | 首頁英雄卡新增「WinTUN 全域通道」快速開關與傳輸模式徽章；設定頁新增「Windows 背景系統服務與 WinTUN 全域通道」Fluent 2 玻璃卡片（三大診斷磁貼、WinTUN／StrictRoute DNS 防洩漏開關、立即重設網路堆疊按鈕與一鍵 UAC 服務生命週期管理）。 |

---

## 2. 自動化測試與驗證結果

> **安全性聲明**：全部自動化測試均在隔離的臨時目錄與獨立 Named Pipe 實例上執行，**完全未更動本機真實 Windows SCM 服務登錄或系統路由表**。

### 2.1 Go 核心測試（`-race` 競爭檢測全數通過）
- 指令：`go -C core vet -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" ./...` → **0 警告、0 錯誤**
- 指令：`go -C core test -race -count=1 -v -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" ./...`

| 測試項目 | 套件 | 結果 | 關鍵驗證證據 |
|---|---|---|---|
| `TestWindowsNamedPipeRESTAndWebSocketZeroTCP` | `core/api` | **PASS (0.07s)** | 純 Windows Named Pipe（零 TCP 端口）完成 `/health`、Bearer 401 攔截、`/system/status`、非提權 `/system/tun` 403 引導，並透過 Named Pipe WebSocket 接收 `snapshot` 與即時 `network_recovery`。 |
| `TestE2EProxyStartHotSwitchAndShieldsAdBlock` | `core/api` | **PASS (0.16s)** | 節點 `Node-A → Node-B` 熱切換僅耗時 **1.58ms**（`StartCount=1` 零重啟）；HTTP/HTTPS 測試廣告域名均由 `.srs` `shields-block` 攔截並推送 `shields_pulse`。 |
| `TestWinTUNCompilationAndDNSLeakAudit` | `core/engine` | **PASS (0.00s)** | 驗證 WinTUN `AutoRoute`/`StrictRoute`/`DNSMode: hijack`/`hijack-dns` 完整編譯與 DNS 零洩漏審計正反案例。 |
| `TestNetworkWatchdogDebouncedAutoReconnect` | `core/engine` | **PASS (0.06s)** | 模擬介面瞬斷抖動不誤觸發、穩定切換後精準觸發單次 `ResetNetwork()` 與恢復事件推播。 |
| `TestDPAPIKeyStoreRoundTripAndNoPlaintextLeak` | `core/warp` | **PASS (0.01s)** | 原生 Windows DPAPI 加密儲存／解密還原一致，磁碟密文不含任何私鑰或 AccessToken 明文。 |
| `core/parser`, `core/schema`, `core/shields` 全套 | 多套件 | **PASS** | 全數通過且 0 Data Race。 |

### 2.2 Windows 建置與 C# ↔ Go 真實跨語言 Named Pipe 測試（8/8 通過）
- `VPangN.CoreClient`、`VPangN.Service`、`VPangN.App (x64 WinUI 3)`、`VPangN.Tests` 全數 **0 警告、0 錯誤** 建置通過。
- `VPangN.Service.exe status` 實機輸出合法 JSON（`service_name: "VPangNCoreService"`, `state: "NotInstalled"`）。
- 指令：`dotnet test windows\VPangN.Tests\VPangN.Tests.csproj --no-build --verbosity normal` → **8/8 通過（2.79s）**

| 測試項目 | 耗時 | 驗證重點 |
|---|---|---|
| `CSharpNamedPipeClient_TalksToGoCoreWithZeroTcpPorts` | 381 ms | 啟動真實 `vpangn-core.exe -pipe ... -listen "" -dpapi`（**零 TCP 端口**），C# `CoreConnectionCoordinator` + `CoreApiClient` + `.NET 9 ClientWebSocket` 純經 Named Pipe 完成初始化、系統狀態讀取、`ResetNetwork` 與即時 WebSocket `network_recovery` 事件接收。 |
| `Coordinator_FallsBackToLocalUserProcessWhenPipeUnavailable` | 1 s | 探測不存在 Pipe 快速判定未安裝，自動無縫回退至本機使用者模式並健康連通。 |
| `WindowsServiceHelper_QueryStatusDoesNotThrowAndReturnsValidState` | 3 ms | 驗證 Win32 `advapi32.dll` 唯讀服務狀態查詢穩定不拋錯。 |
| `CSharpCoreClient_FullLifecycleWithLiveGoCore` | 996 ms | Phase 2 完整生命週期（URI 匯入、QX 轉 `.srs`、規則測試、毫秒熱切換 `StartCount=1`、Shields 切換）全數回歸通過。 |
| `BidirectionalConfigStoreTests` (4 項) | 3–52 ms | 三層編輯器雙向即時同步與錯誤定位全數通過。 |

---

## 3. 實機 WinUI 3 介面截圖驗收

已實機啟動最新建置之 `VPangN.App.exe`（經由 `CoreConnectionCoordinator` 接通 Phase 3 `vpangn-core.exe`），擷取 1204×792 實機畫面並逐張檢視，確認無元件重疊、文字裁切或異常狀態列：

- **首頁儀表板（新增 WinTUN 全域通道開關）**：`docs/screenshots/phase3-dashboard.png`
- **設定與系統服務頁（服務生命週期、WinTUN 驅動診斷、DNS 防洩漏審計與斷網重連監控）**：`docs/screenshots/phase3-settings.png`

---

## 4. 下一步
等待確認 Phase 3 驗收通過後，將展開 **Phase 4：Android 原生端（Kotlin / Jetpack Compose / Material 3 + `gomobile` `libbox.aar` + `VpnService`）** 的實作計畫與任務清單。
