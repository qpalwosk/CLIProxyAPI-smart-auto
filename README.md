# Smart Auto

繁體中文 · [English](README.en.md)

在 T3 選一次 `smart-auto`，就能在同一段對話裡從問答、規劃一路做到實作和審查。外掛在本機判斷任務需要的推理強度，再依可用模型、剩餘額度和對話紀錄選模型。這個決策不額外呼叫推理模型。手動選定上游模型時，外掛不介入。

[安裝與 T3 設定](docs/smart-auto-install.zh-TW.md) · [切換調度策略](#切換調度策略) · [完整調度規則](cmd/smart-auto/README.zh-TW.md) · [安全與排錯](docs/smart-auto-security.zh-TW.md) · [Gemini Web](tools/gemini-web/README.md)

## 同一段對話，四種任務

| 你輸入的訊息 | 推理強度 | 選擇原因 |
| --- | --- | --- |
| `什麼是程式碼審查？` | Low | 只需要解釋概念，優先沿用可用的上一個模型 |
| `請規劃登入流程` | XHigh | 需要先設計方案 |
| `開始實作登入流程，加上測試` | Medium | 進入開發階段，工具續接通常沿用原模型 |
| `請審查這次的修改` | XHigh | 針對實際變更做審查 |

一般任務由 Astra、Opus 5.6、Neon 處理。`摘要這篇文章` 這類研究摘要使用 Medium，額度平手時優先選用 Sonnet 5.6、Helium。`搜尋並修改程式` 則歸為 Medium 開發任務。分類也參考規劃模式、程式碼區塊、附件、路徑與工具使用情形。

支援 Responses 串流的客戶端會在開頭看到實際選擇，例如 `🧭 Smart Auto → Astra · reasoning: xhigh`。

## 為什麼有時換模型，有時不換？

下圖是一個真實的額度面板。每個供應商各有 5 小時與每週兩種額度，右側是 Smart Auto 在預設 `balanced` 策略下的選擇，結果由[調度測試](cmd/smart-auto/quota_test.go)的 `TestQuotaPanelExample` 驗證。

![額度面板與 Smart Auto 的選擇](docs/images/smart-auto-quota.zh-TW.svg)

- **任一額度用完就排除**。剩不到 10% 也先排除，除非它快要重置，或這是延續同一模型的 Low 問題。
- **簡單問題優先黏著**。Low 問題沿用上一個模型，對話不會一直換手。
- **快重置的額度先用**。5 小時額度剩最後 30 分鐘、每週額度剩最後 6 小時，就優先使用，越早重置越先。
- **其他情況平均消耗每週額度**。選每週剩餘比例最高者。週額度讀不到時以 50% 參與排序。
- Claude 的 Opus 5.6 與 Sonnet 5.6 共用額度，Antigravity 的 Neon 與 Helium 共用額度。

只啟用你願意分享對話內容的供應商。

## 切換調度策略

調度規則可以換。在 `config.yaml` 的 `plugins.configs.smart-auto` 改一行 `policy`，存檔後約 5 秒自動生效，不必重啟代理。這項功能需要 Smart Auto 1.6.0 以上，舊版請先依[安裝指南](docs/smart-auto-install.zh-TW.md#5-背景執行升級與回復)升級外掛。

```yaml
plugins:
  configs:
    smart-auto:
      enabled: true
      policy: balanced
```

| policy | 適合誰 | 判斷順序 |
| --- | --- | --- |
| `balanced`（預設） | 大多數人。簡單問題不換手，其他平均消耗 | Low 黏著 → 快重置 → 每週剩餘 |
| `sticky` | 重視提示快取與對話一致，所有任務都盡量不換手 | 黏著 → 快重置 → 每週剩餘 |
| `reset-first` | 不想浪費任何快重置的額度 | 快重置 → Low 黏著 → 每週剩餘 |
| `even` | 只想讓各家每週用量一樣 | 每週剩餘 |
| `preferred` | 有偏好的供應商，額度不夠才換 | Low 黏著 → `provider-order` → 快重置 → 每週剩餘 |

同一組額度在不同策略下的選擇如下。假設上一回合用 Opus，Codex 5 小時剩 50%、每週剩 76%，Claude 每週剩 47%，Gemini 每週剩 13% 但 5 小時後重置。這組數字和上方圖片不同，表中 10 個結果都由[策略測試](cmd/smart-auto/policy_test.go)的 `TestPoliciesChooseDifferently` 驗證。

| 設定 | 下一個 Medium 開發請求 | 下一個 Low 問題 |
| --- | --- | --- |
| `policy: balanced` | **Neon**，Gemini 快重置 | **Opus**，Low 黏著 |
| `policy: reset-first` | **Neon** | **Neon**，快重置排在黏著前面 |
| `policy: sticky` | **Opus**，沿用上一個模型 | **Opus** |
| `policy: even` | **Astra**，Codex 每週剩最多 | **Astra** |
| `policy: preferred` 加 `provider-order: [claude]` | **Opus**，偏好 Claude | **Opus** |

其他可調整的項目都寫在同一段，省略時使用預設值。

```yaml
    smart-auto:
      enabled: true
      policy: preferred
      provider-order: [claude, codex, antigravity]  # 使用 preferred 時必填
      exclude-providers: [antigravity]              # Smart Auto 永遠不選，手動選模不受影響
      reserve-percent: 10                           # 低於此比例先排除，預設 10
      short-reset-minutes: 30                       # 5 小時額度剩幾分鐘算快重置，預設 30
      week-reset-hours: 6                           # 每週額度剩幾小時算快重置，預設 6
      # rank: [reset-soon, week-left, health]       # 自訂判斷順序，會覆蓋 policy
```

`rank` 可用的條件有 `low-sticky`（Low 問題沿用上一個模型）、`reset-soon`（快重置）、`week-left`（每週剩餘比例）、`provider-order`（偏好順序）、`lite`（研究摘要優先用 Sonnet 5.6、Helium）、`sticky`（沿用上一個模型）、`health`（近期成功率與速度）。由左到右比較，第一個分出高下的條件決定結果。

不論哪種策略，工具執行到一半都會固定原模型，用完的額度一律排除。設定寫錯（例如策略名稱拼錯，或用了 `preferred` 卻沒填 `provider-order`）時沿用上一個有效策略，紀錄會出現 `smart-auto config ignored` 和原因。目前生效的策略會以 `smart-auto policy=...` 寫進紀錄。

## 手動控制

一般模式下，在訊息開頭指定強度即可繼續自動選模，例如 `/low 修正錯字`、`/medium 修復登入錯誤`、`/xhigh 審查權限設計`。規劃模式與 `smart-review` 固定使用 XHigh。

Gemini Web 是實驗性選配，自動轉送預設關閉。安裝並登入後，用 `gw: 什麼是光合作用？` 開始，再用 `gw: 那葉綠素呢？` 續問。`nogw:` 跳過網頁直通，問題仍會交給一般模型。請勿向網頁傳送機密。

本專案從原作者 router-for-me 的 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 複製並修改。
