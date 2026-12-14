# VPangN（唯鵬鵬）核心架構與 API 規格（Phase 1）

## 1. 模組分層

| 模組 | 職責 | 關鍵檔案 |
| :--- | :--- | :--- |
| `core/schema` | 統一設定檔 `VPangNConfig` 結構定義、開箱預設值、結構化欄位路徑校驗器、Draft 2020-12 JSON Schema 產生器 | `config.go`, `defaults.go`, `validate.go`, `jsonschema.go` |
| `core/warp` | Curve25519 金鑰生成、Cloudflare WARP API 自動註冊與 3-byte `reserved` 解析、`AES-256-GCM` 加密金鑰庫、Anycast 併發延遲掃描器 | `keys.go`, `keystore.go`, `register.go`, `scanner.go` |
| `core/parser` | 7 大協議 URI（VLESS/REALITY/XHTTP、VMess、Trojan、SS、Hysteria2、TUIC、WireGuard）與訂閱解碼、國旗辨識、Quantumult X 與 AdGuard/OISD/EasyList 轉二進位 `.srs` 編譯器 | `uri.go`, `subscription.go`, `region.go`, `qx_srs.go` |
| `core/shields` | 三段去廣告護盾（`off` / `standard` / `aggressive`）、種子與遠端 ETag 規則編譯、DNS/Route/QUIC-UDP443 三重攔截生成、即時攔截與省流量統計器 | `manager.go`, `stats.go` |
| `core/engine` | `ProxyEngine` 統一抽象、`sing-box v1.14.9` 現代化編譯與執行器（`endpoints` WireGuard＋鏈式 `detour`、Rule Actions、毫秒級 `Selector` 熱切換）、`XrayAdapter` 預留、`TelemetryTracker`、離線規則命中測試器 | `interface.go`, `compiler.go`, `singbox_engine.go`, `tracker.go`, `rulematch.go`, `xray_adapter.go` |
| `core/api` | 本地 HTTP REST + WebSocket 控制介面（Loopback 綁定 + Bearer Token 保護，預留 Windows Named Pipe / UDS Listener 抽象） | `server.go`, `ws.go` |
| `core/cmd/vpangn-core` | 獨立背景執行檔與 Schema 匯出 CLI | `main.go` |

## 2. 本地控制 API 端點總覽（`127.0.0.1:29091`）

| 方法與路徑 | 用途 |
| :--- | :--- |
| `GET /api/v1/health` | 健康檢查（回傳產品名稱 `VPangN`、品牌 Slogan `唯鵬鵬` 與版本） |
| `GET /api/v1/status` | 查詢引擎狀態、語意主題色（`disconnected` / `warp_protected` / `node_accelerated`）、即時流量與護盾摘要 |
| `POST /api/v1/connect` | 啟動核心（未註冊 WARP 時自動註冊並加密存檔） |
| `POST /api/v1/disconnect` | 優雅關閉核心 |
| `POST /api/v1/reload` | 套用結構變更（如切換護盾層級或新增分流規則）並重載核心 |
| `PUT /api/v1/groups/{tag}/select` | **毫秒級不斷流熱切換**（透過 `Selector.SelectOutbound` 即時切換出口，絕不重啟 TUN 或入站） |
| `GET /api/v1/config` / `PUT /api/v1/config` | 讀寫 `VPangNConfig`（寫入前自動執行完整校驗，錯誤時回傳 422 與欄位路徑） |
| `POST /api/v1/config/validate` | 即時校驗設定檔（驅動三層視覺／程式碼編輯器紅線標註） |
| `GET /api/v1/config/schema` | 回傳 Draft 2020-12 JSON Schema（另同步輸出至 `docs/vpangn.schema.json`） |
| `POST /api/v1/import/uri` | 從剪貼簿／QR Code／Base64 清單批次解析並匯入節點 |
| `POST /api/v1/import/subscription` | 拉取遠端訂閱並解析節點與流量配額 |
| `POST /api/v1/rules/convert-qx` | 解析 Quantumult X 規則並編譯為二進位 `.srs` 規則集 |
| `POST /api/v1/nodes/ping` | 批次併發節點延遲測速 |
| `POST /api/v1/warp/register` | 自動註冊／載入 WARP 憑證（僅回傳非敏感中繼資訊，不洩漏私鑰） |
| `POST /api/v1/warp/scan` | 併發掃描 WARP Anycast 端點延遲並可套用最快入口 |
| `PUT /api/v1/shields/level` | 三段切換護盾（`off` / `standard` / `aggressive`）與 QUIC 攔截開關 |
| `GET /api/v1/shields/stats` | 取得今日攔截廣告數、預估節省流量、熱門攔截域名與近期攔截事件 |
| `POST /api/v1/routing/test` | 即時規則命中測試（輸入網址／域名／IP 立即回傳命中層級、規則與最終出口） |
| `WS /api/v1/ws/events` | 即時推播串流：`snapshot`、`status`、`traffic`（每秒速率）、`shields_pulse`（攔截微光脈衝） |

## 3. 建置標籤規範

建置或測試 `vpangn-core` 時使用標準 `sing-box` 功能建置標籤：

```text
-tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor"
```
