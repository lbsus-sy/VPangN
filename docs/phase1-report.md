# VPangN（唯鵬鵬）Phase 1 測試與驗收報告

- **階段**：Phase 1 — Go 核心中樞（`vpangn-core`）與自動化驗證
- **環境**：`go1.27.4 windows/amd64`、`github.com/sagernet/sing-box v1.14.9`
- **建置標籤**：`with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor`
- **日期**：2026-12-14

---

## 一、交付物清單

1. **統一設定 Schema 與校驗器（`core/schema`）**
   - `config.go`、`defaults.go`、`validate.go`、`jsonschema.go`
   - 支援開箱即用 WARP、5 大預設策略組（AI 服務、串流媒體、港台日韓加速、廣告攔截、區網直連）、三段 Shields 護盾、現代化 DoH DNS、預留關閉之 `labs.https_rewrite` 與 `engine.xray_bridge`
   - 已輸出標準 Draft 2020-12 JSON Schema 至 `docs/vpangn.schema.json`
2. **內建 Cloudflare WARP（`core/warp`）**
   - Curve25519 金鑰對生成、Cloudflare WARP API 自動註冊與 3-byte `reserved` 解析
   - `AES-256-GCM` + `HKDF-SHA256` 本機加密金鑰庫（`KeyStore` 介面預留 Windows DPAPI / Android Keystore）
   - Anycast IP/Port 併發延遲掃描與最低延遲自動挑選
3. **協議解析與 Quantumult X 轉 `.srs`（`core/parser`）**
   - 完整支援 `vless://`（含 REALITY / Vision / WS / gRPC / HTTPUpgrade / XHTTP）、`vmess://`、`trojan://`、`ss://`（SIP002 & Legacy）、`hysteria2://` / `hy2://`、`tuic://`、`wireguard://` / `wg://`
   - Base64／純文字訂閱批次解碼、`Subscription-Userinfo` 流量解析、節點地區與國旗自動辨識
   - Quantumult X（`HOST` / `HOST-SUFFIX` / `HOST-KEYWORD` / `HOST-WILDCARD` / `IP-CIDR` / `IP6-CIDR` / `GEOIP`）與 AdGuard / OISD / EasyList / Hosts 規則直接透過 `sing-box/common/srs.Write` 編譯為二進位 `.srs`
4. **Brave 風格去廣告護盾（`core/shields`）**
   - 三段切換（`off` / `standard` / `aggressive`）、內建離線種子 `.srs` 與遠端 ETag 增量更新
   - 同時於 DNS 層（`reject`）與 Route 層（一般流量＋廣告域名 `QUIC` / `UDP/443` 防繞過封鎖）生效，並尊重使用者白名單優先權
   - 即時統計追蹤器（今日攔截數、預估節省流量、熱門域名 Top-N、每日滾動持久化與即時事件訂閱）
5. **代理引擎抽象與 sing-box 主核（`core/engine`）**
   - `ProxyEngine` 介面與 `XrayAdapter` 擴充預留（自動識別 `xhttp` 等需 Xray 承載之節點）
   - `sing-box v1.14.9` 現代化編譯器：WireGuard/WARP 編譯至 `endpoints`、支援一鍵「自訂節點 + WARP 落地（`detour`）」與 `urltest` 容災回退 WARP
   - `Selector.SelectOutbound` 毫秒級不斷流熱切換（零 TUN／入站重啟）
   - `TelemetryTracker` 掛鉤 `Router.AppendTracker`，即時計算上下行速率並即時捕獲 Shields 攔截事件
   - 離線規則命中模擬器 `EvaluateRuleMatch`（支援 URL／域名／IP 與 `.srs` 規則集）
6. **本地控制介面與執行檔（`core/api` & `core/cmd/vpangn-core`）**
   - Loopback 綁定 + Bearer Token 認證之全套 REST API + WebSocket（`snapshot` / `status` / `traffic` / `shields_pulse`）
   - 純 Go `CGO_ENABLED=0` 獨立編譯 `vpangn-core.exe`（62.9 MB）成功通過

---

## 二、自動化測試與靜態分析結果

### 1. 靜態檢查與獨立建置
| 項目 | 指令 | 結果 |
| :--- | :--- | :--- |
| Go Vet 靜態分析 | `go -C core vet -tags "with_quic,with_utls,with_wireguard,with_clash_api,with_gvisor" ./...` | ✅ PASS（0 錯誤／0 警告） |
| JSON Schema 匯出 | `go -C core run -tags "..." ./cmd/vpangn-core -export-schema ../docs/vpangn.schema.json` | ✅ PASS（633 行有效 Draft 2020-12 Schema） |
| 獨立執行檔建置 | `CGO_ENABLED=0 go -C core build -tags "..." ./cmd/vpangn-core` | ✅ PASS（輸出 `vpangn-core.exe`） |

### 2. 全套件單元測試與競態檢測（`-race`）
| 套件 | 驗證重點 | 結果（`-race -count=1`） |
| :--- | :--- | :--- |
| `core/schema` | 預設設定有效、深拷貝與語意色映射、節點／REALITY／XHTTP 精準欄位路徑報錯、CIDR/Regex 校驗、JSON Schema | ✅ PASS（8.059s） |
| `core/warp` | Curve25519 密鑰與 3-byte `reserved`、AES-256-GCM 加解密與竄改偵測、Mock API 註冊與本地快取複用、併發端點測速排序 | ✅ PASS（5.487s） |
| `core/parser` | 7 大協議（含 REALITY/XHTTP/Salamander/WireGuard）解析、國旗辨識、Base64 訂閱與 Userinfo、QX & AdGuard 編譯 `.srs` 往返反序列化 | ✅ PASS（6.784s） |
| `core/shields` | 三段護盾、白名單優先、DNS/Route/QUIC/UDP-443 規則生成、ETag 304 快取更新、即時統計脈衝與持久化重載 | ✅ PASS（7.537s） |
| `core/engine` | WARP `endpoints`＋鏈式 `detour` 編譯、`urltest` WARP 容災、Shields＋QX `.srs`＋AI＋LAN 規則命中測試、`XrayAdapter` 偵測 | ✅ PASS（1.623s） |
| `core/api` | Token 驗證、422 結構化校驗回傳、WARP 註冊不洩漏私鑰、QX 轉 `.srs`、URI 匯入、護盾切換與 **實機 E2E 整合測試** | ✅ PASS（1.713s） |

### 3. 實機端對端整合測試（`TestE2EProxyStartHotSwitchAndShieldsAdBlock`）實測證據
- **代理啟動**：透過 `POST /api/v1/connect` 啟動內嵌 `sing-box v1.14.9`，`StartCount = 1`、`SemanticState = node_accelerated`，HTTP 流量成功經由 `Node-A` 送達目標伺服器並回傳 `VPANGN-TARGET-OK`。
- **不斷流熱切換**：透過 `PUT /api/v1/groups/proxy-select/select` 自 `Node-A` 切換至 `Node-B`：
  - 實測切換耗時：**`1.05ms`（無 race）～ `1.63ms`（啟用 `-race`）**
  - `StartCount` 維持 **`1`**（零引擎／入站／TUN 重啟）
  - 後續請求立即改走 `Node-B` 並驗證 `hitsA` 不再增加、`hitsB` 遞增。
- **系統級廣告攔截與即時推送**：
  - 經由代理向測試廣告域名 `ad.test.vpangn.local` 發起 HTTP (`:80`) 與 HTTPS CONNECT (`:443`) 連線，兩者皆在 1ms 內遭二進位 `.srs` 規則與 `outbound/block[shields-block]` 阻斷（`operation not permitted`）。
  - `GET /api/v1/shields/stats` 驗證 `today_blocked_count >= 1`、`today_saved_bytes > 0`。
  - Live WebSocket 連線即時收到 `type: "shields_pulse"` 事件（含 `ad.test.vpangn.local`）。

---

## 三、Phase 1 驗收結論

Phase 1 所有核心模組與自動化測試（含 `-race` 競態檢測與實機 E2E 整合驗證）均已全數通過。**等待您的最終確認，核准後將產出 Phase 2（Windows WinUI 3 原生介面與三層視覺編輯器）Implementation Plan 與 Task List！**
