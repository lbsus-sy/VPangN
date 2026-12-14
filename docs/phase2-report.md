# VPangN（唯鵬鵬）Phase 2 介面截圖與互動驗收報告

- **階段**：Phase 2 — Windows 原生介面（WinUI 3 / Fluent 2）與三層視覺編輯器
- **技術棧**：`.NET 9.0`、`Microsoft.WindowsAppSDK 1.7.250401001`、`WindowsSdkPackageVersion 10.0.26100.57`、`CommunityToolkit.Mvvm 8.4.0`、`H.NotifyIcon.WinUI 2.3.0`、內嵌 Phase 1 `vpangn-core.exe`
- **日期**：2026-12-14

---

## 一、交付模組總覽

1. **`windows/VPangN.CoreClient`（核心通訊與雙向狀態中樞）**
   - `Models/VPangNConfig.cs` & `Models/ApiDtos.cs`：與 Go `core/schema` 1:1 對應的強型別設定與 API 模型。
   - `Services/CoreApiClient.cs` & `CoreWebSocketClient.cs`：完整覆蓋 19 個 REST 端點（Bearer Token 認證）與自動重連 WebSocket（`snapshot` / `status` / `traffic` / `shields_pulse`）。
   - `Services/CoreProcessManager.cs`：啟動與管理本機 `vpangn-core.exe`、自動分配隨機認證 Token 與健康檢查。
   - `Services/BidirectionalConfigStore.cs`：三層視覺／原始碼編輯器單一真相中樞（表單 ↔ 拖曳分流畫布 ↔ JSON 原始碼即時同步 + JSON 精準錯誤行號定位）。
   - `ViewModels/MainViewModel.cs`：統一協調所有頁面狀態、語意主題色、即時流量環狀緩衝與熱切換命令。
2. **`windows/VPangN.App`（WinUI 3 / Fluent 2 原生應用）**
   - **視覺與品牌系統**：`MicaBackdrop (BaseAlt)` 雲母磨砂、自動跟隨 Windows 深淺色、啟動頁與標題列／首頁底部優雅呈現「**VPangN · 唯鵬鵬**」、四態語意色彩（未連線深灰藍 / WARP 暖金琥珀 / 自訂節點電光藍翡翠綠 / Shields 攔截微光脈衝）。
   - **自訂原生控制項**：`HeroConnectButton`（同心圓呼吸光環一鍵秒連）、`SmoothTrafficChart`（硬體加速 Catmull-Rom 貝茲平滑上下行曲線圖）、`ShieldsPulseCard`（今日攔截數／省流量／三段護盾／微光脈衝動畫）、`JsonCodeEditorControl`（本地離線零 CDN WebView2 JSON Schema 自動補全＋語法高亮＋紅線錯誤標註編輯器）。
   - **系統匣（`H.NotifyIcon.WinUI`）**：動態語意狀態圖示（`tray-disconnected.ico` / `tray-warp.ico` / `tray-connected.ico`）與原生 PopupMenu 快速切換節點、模式與護盾。
   - **完整頁面**：`DashboardPage`、`NodesPage`、`GroupsPage`、`ShieldsPage`、`EditorPage`（三層雙向編輯器）、`SettingsPage`（含預設關閉之實驗室 HTTPS 重寫與品牌關於頁）。
3. **`windows/VPangN.Tests`（自動化與實機聯調測試）**
   - `BidirectionalConfigStoreTests.cs` 與 `CoreLiveIntegrationTests.cs`。

---

## 二、建置與自動化測試結果

| 驗證項目 | 指令 / 對象 | 結果 |
| :--- | :--- | :--- |
| `VPangN.CoreClient` 建置 | `dotnet build --no-restore windows\VPangN.CoreClient\VPangN.CoreClient.csproj` | ✅ PASS（0 警告、0 錯誤） |
| `VPangN.App` WinUI 3 建置 | `dotnet build --no-restore -p:Platform=x64 windows\VPangN.App\VPangN.App.csproj` | ✅ PASS（0 警告、0 錯誤） |
| `VPangN.Tests` 單元與實機聯調測試 | `dotnet test --no-build -v normal windows\VPangN.Tests\VPangN.Tests.csproj` | ✅ PASS（5 / 5 通過，耗時 1.64s） |

### 實機聯調測試（`CSharpCoreClient_FullLifecycleWithLiveGoCore`）驗證明細
- 自動拉起 Phase 1 實機編譯之 `vpangn-core.exe` 並完成 `GET /api/v1/health`（驗證「唯鵬鵬」品牌回應）與 WebSocket 訂閱。
- 成功載入 Draft 2020-12 JSON Schema（`GET /api/v1/config/schema`）。
- 透過 `POST /api/v1/import/uri` 匯入 VLESS REALITY + Trojan 節點並自動識別國旗與地區。
- 透過 `POST /api/v1/rules/convert-qx` 將 Quantumult X 規則編譯為二進位 `.srs`。
- 透過 `POST /api/v1/routing/test` 驗證廣告域名命中 `shields`、OpenAI 命中 `ai-services`。
- 啟動代理並透過 `PUT /api/v1/groups/proxy-select/select` 熱切換至 `日本-Trojan`，驗證引擎 `StartCount` 維持 **`1`（零重啟）**。
- 切換 `VPangN Shields` 至 `aggressive` 並優雅斷開連線。

---

## 三、實機啟動與介面截圖驗收

實機啟動 `VPangN.App.exe`（接通真實 `vpangn-core.exe`，標題列顯示「核心已就緒」）並以 `PrintWindow (PW_RENDERFULLCONTENT)` 擷取 1204×792 高解析畫面，且於實機檢視過程中修正了啟動時 `H.NotifyIcon` `SecondWindow` 例外（改用原生 `PopupMenu`）以及 5 處排版對齊細節：

- 首頁儀表板：`docs/screenshots/phase2-dashboard.png`
- Quantumult X 視覺化策略組卡片：`docs/screenshots/phase2-groups.png`
- VPangN Shields 系統級去廣告護盾：`docs/screenshots/phase2-shields.png`
- 三層雙向視覺編輯器：`docs/screenshots/phase2-editor.png`

---

## 四、Phase 2 驗收結論

Phase 2 Windows 原生 WinUI 3 應用與三層雙向編輯器已達成 **0 警告、0 錯誤編譯**、**C# ↔ Go 核心全流程聯調通過**，以及 **實機啟動視覺驗收通過**。等待您確認後即可產出 **Phase 3（Windows 系統服務與 WinTUN 全域通道）** Implementation Plan 與 Task List！
