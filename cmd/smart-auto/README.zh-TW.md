# Smart Auto 1.6.0

[首次安裝與 T3 設定](../../docs/smart-auto-install.zh-TW.md) · [Gemini Web](../../tools/gemini-web/README.md) · [安全與排錯](../../docs/smart-auto-security.zh-TW.md)

這個分支以 CLIProxyAPI v8.1.27 為基礎。調度外掛與測試位於 `cmd/smart-auto`。Gemini Web 直通功能位於 `internal/geminiweb`，由 Responses HTTP 處理器呼叫。外掛在代理程序內執行，不需另一個路由服務。T3 可同時保留原生直連與代理兩個 Provider。

## 選模方式

規劃及審查使用 XHigh，開發、除錯與研究摘要使用 Medium，快速問答及輕量修改使用 Low。一般任務由 Astra、Opus 5.6、Neon 處理，資料蒐集與摘要在額度條件相同時可優先選用 Sonnet 5.6、Helium。1.4 起依下列順序選模。

1. 工具執行中維持原模型。Low 新回合優先沿用可用的原模型。
2. 其餘先用即將重置的額度。5 小時額度看最後 30 分鐘，週額度看最後 6 小時，同時符合時先選較早重置者。
3. 再選週剩餘比例最高的供應商，讓週使用率逐漸接近。平手時依序比較輕量模型適用性、黏著性、成功率與速度，最後輪替。

兩個額度分開記錄，任一用盡即排除。剩不到 10% 的時段保留給該時段即將重置、Low 黏著或工具續接的情況。每筆資料最多保留 15 分鐘，重置後失效。週額度未知時以 50% 排序，紀錄仍顯示 unknown。重置時間未知時不給優先權。Codex 與 Claude 依實際回應標頭更新，沒有額外模型請求。Gemini Web 直通維持原規則。

## 調度策略

上面是預設 `balanced` 策略。1.6 起可在 `config.yaml` 的 `plugins.configs.smart-auto` 用 `policy` 切換 `balanced`、`sticky`、`reset-first`、`even`、`preferred`，或用 `rank` 自訂判斷順序，並可設定 `provider-order`、`exclude-providers`、`reserve-percent`、`short-reset-minutes`、`week-reset-hours`。代理熱重載設定時會通知外掛，存檔即生效。設定錯誤時沿用上一個有效策略。各策略說明與範例見[主說明](../../README.md#切換調度策略)，實作位於 `policy.go`。

## 思考過程標示與重試改派

`smart-auto`／`smart-review` 的 Responses 串流會在開頭插入一段推理摘要，例如 `🧭 Smart Auto → Astra · reasoning: xhigh`（只顯示暱稱，避免模型 ID 中的 xhigh 字樣與實際 reasoning 混淆），Gemini Web 直通則顯示 `Gemini Web · 代理未呼叫推理模型，網頁用量未知`。這段摘要的 ID 以 `rs_smartauto_` 開頭，客戶端下一回合送回時，代理會先移除，不會轉送上游。

同一對話在兩分鐘內送出完全相同的請求，視為客戶端重試失敗的請求（例如上游 429 或本機冷卻）。外掛會讓原模型暫停一分鐘，並改派其他可用模型，避免一直黏著被限流的模型。
