# VPangN（唯鵬鵬）Phase 4 測試與驗收報告

> **階段目標**：Android 原生客戶端（Kotlin / Jetpack Compose / Material 3 + `VpnService` + `gomobile` `libbox.aar`）、分應用代理（Per-App VPN）、Quick Settings 快速設定磁貼與常駐通知欄即時速率顯示。  
> **建置日期**：2026-12-14  
> **驗證狀態**：**全數通過 ✅（0 警告、0 錯誤、真實 `libbox.aar` 與 `app-debug.apk` 產出完成）**

---

## 1. 開發工具鏈與真實建置產物

| 工具／產物 | 版本／規格 | 路徑與大小 |
|---|---|---|
| Android SDK & NDK | API 35 (`platforms;android-35`), Build-Tools 35.0.0, NDK `27.2.12479018` (r27c) | `%LOCALAPPDATA%\Android\Sdk` |
| `gomobile` / `gobind` | `github.com/sagernet/gomobile v0.1.12` + `Go 1.27.4` | `%USERPROFILE%\go\bin\gomobile.exe` |
| Gradle / Kotlin / Compose | Gradle `8.11.1` Wrapper, AGP `8.7.3`, Kotlin `2.1.0`, Compose BOM `2024.12.01`, OpenJDK `21.0.10` | `android/gradlew.bat` |
| **Go 核心 AAR 產物** | `libbox.aar`（`io.vpangn.libbox.*` + `arm64-v8a/libbox.so` + `x86_64/libbox.so`） | `android/app/libs/libbox.aar` (**35,148,055 bytes / 33.52 MB**) |
| **Android 可安裝 APK** | `app-debug.apk`（`minSdk=26`, `targetSdk=35`, ABI 嚴格對齊 `arm64-v8a` + `x86_64`） | `android/app/build/outputs/apk/debug/app-debug.apk` (**53,072,394 bytes / 50.61 MB**) |

---

## 2. 交付架構與模組清單

### 2.1 Go 共享核心 Android 橋接層（`core/` — 零 UI 邏輯重複）
| 檔案 | 功能說明 |
|---|---|
| `core/engine/mobile_platform.go` & `dup_unix.go` / `dup_windows.go` | 實作 `sing-box v1.14.9` 完整 `adapter.PlatformInterface` 與 `tun.DefaultInterfaceMonitor`：`OpenInterface` 呼叫 Android `openTun` 取得 `tunFd` 並 `syscall.Dup` 交給 `sing-tun`；`AutoDetectInterfaceControl` 呼叫 `VpnService.protect(fd)` 杜絕路由迴圈；`UpdateDefaultInterface` 接收 Android 網路切換通知。 |
| `core/engine/singbox_engine.go` & `core/api/server.go` | 支援注入 `PlatformInterface` 與 `EventSink`（所有 `status` / `traffic` / `shields_pulse` / `network_recovery` 事件同步推播至 Android）。 |
| `core/libbox/libbox.go` & `bind_dep.go` | 匯出 `gomobile` 介面 `AndroidPlatformBridge` 與控制器 `VPangNCore`，將所有控制呼叫於進程內直接派發至 `core/api.Server`（**零本地 TCP 端口**、100% 複用 Phase 1–3 核心能力）。 |
| `core/scripts/build_android_aar.ps1` | 一鍵透過 `sagernet/gomobile bind`（`-javapkg=io.vpangn -libname=box -androidapi 26`）交叉編譯產出 `android/app/libs/libbox.aar`。 |

### 2.2 Android 原生端（`android/app/src/main/java/io/vpangn/app/`）
| 模組 | 檔案 | 功能說明 |
|---|---|---|
| **系統 VPN 與服務** | `vpn/VPangNVpnService.kt` | 實作 `VpnService` + Android 14/15 合規 `foregroundServiceType="specialUse"`，注入 `tunFd` 與 `protect(fd)`，套用分應用規則，並以 `ConnectivityManager.NetworkCallback` 在 Wi-Fi ↔ 5G 切換時自動呼叫 `resetNetwork()` 與 `updateDefaultInterface()` 不斷流重連。 |
| **常駐通知欄速率** | `vpn/VpnNotificationManager.kt` | 低干擾常駐前景通知，隨 `libbox.aar` 推送即時更新「↓ 下行速率 · ↑ 上行速率 · 🛡️ 攔截數」，並內建一鍵「中斷連線」動作。 |
| **快速設定磁貼** | `tile/VPangNTileService.kt` | Android Quick Settings `TileService`，即時同步連線狀態與語意副標題，免開啟 App 一鍵切換（相容 API 34+ `PendingIntent` 授權跳轉）。 |
| **核心橋接與資料層** | `data/CoreBridge.kt`, `data/models/VPangNConfig.kt`, `data/BidirectionalConfigStore.kt`, `data/PerAppRepository.kt` | 強型別封裝 `io.vpangn.libbox.VPangNCore`、三層編輯器雙向即時同步引擎，以及保證自動排除 `io.vpangn.app` 本身的分應用策略倉庫。 |
| **Material 3 原生介面** | `ui/theme/Theme.kt`, `ui/components/*`, `ui/screens/*`, `MainActivity.kt` | 支援 Android 12+ **Dynamic Color** 動態取色、統一四段狀態語意色（靜謐深灰藍 / WARP 暖金琥珀 / 節點電光藍翡翠綠 / Shields 微光脈衝）、原生 Canvas 貝茲速率曲線圖、一鍵秒連呼吸光環、五大導覽頁（儀表板、節點庫與 WARP、策略組與 Shields、三層雙向編輯器、分應用代理與設定）及「VPangN · 唯鵬鵬」品牌啟動頁與關於卡。 |

---

## 3. 自動化測試驗證結果

### 3.1 Go 核心與 `core/libbox` 測試（`-race` 全部通過）
- 指令：`go -C core test -race -count=1 -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" ./...`
- 結果：**7 / 7 套件全數 PASS（0 Data Race）**：
  - `github.com/vpangn/vpangn/core/libbox` — **PASS**（`TestVPangNMobileCoreInProcessBridgeAndEvents` 驗證零 TCP 進程內呼叫、URI 匯入、QX 轉 `.srs`、Shields 攔截命中測試、`SetTunJSON` 防洩漏審計與 `AndroidPlatformBridge.OnEvent` 即時事件回呼）
  - `core/api`, `core/engine`, `core/parser`, `core/schema`, `core/shields`, `core/warp` — **全數回歸 PASS**

### 3.2 `libbox.aar` 與 `app-debug.apk` 產物結構驗證
- 以 `javap` 驗證 `libbox.aar` 內 `classes.jar` 精準匯出 `io.vpangn.libbox.Libbox`、`AndroidPlatformBridge` 與 `VPangNCore` 全部 23 個原生方法。
- 驗證 `app-debug.apk`（50.61 MB）成功打包 `lib/arm64-v8a/libbox.so`（48.21 MB）與 `lib/x86_64/libbox.so`（51.46 MB），且 `abiFilters` 嚴格過濾確保無未對齊之 32 位元 ABI 殘留。

### 3.3 Android Gradle JVM 單元測試（5/5 通過，0 警告）
- 指令：`.\gradlew.bat :app:testDebugUnitTest :app:assembleDebug --no-daemon --offline`
- 結果：**BUILD SUCCESSFUL（0 編譯警告、0 Manifest 警告、5 / 5 測試通過，耗時 0.241s）**：
  1. `bidirectionalConfigStore_SyncsVisualFormAndRawJsonBothWays` — **PASS**
  2. `bidirectionalConfigStore_MoveRoutingRuleNormalizesOrder` — **PASS**
  3. `perAppPolicy_AlwaysPreventsSelfVpnRoutingLoop` — **PASS**（驗證全部應用／黑名單／白名單／空白名單下均 100% 排除自身防迴圈）
  4. `viewModel_FullMobileLifecycleHotSwitchShieldsAndPerApp` — **PASS**（驗證初始化、VPN 啟停、毫秒熱切換、Shields 三段切換與微光脈衝、36 筆速率環形緩衝、規則測試與分應用持久化）
  5. `formatters_RenderReadableChineseAndUnits` — **PASS**
