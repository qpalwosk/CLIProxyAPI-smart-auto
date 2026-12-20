# Smart Auto

繁體中文 · [English](README.en.md)

在 T3 選一次 `smart-auto`，就能在同一段對話裡從問答、規劃一路做到實作和審查。外掛在本機判斷任務需要的推理強度，再依可用模型、剩餘額度和對話紀錄選模型。這個決策不額外呼叫推理模型。手動選定上游模型時，外掛不介入。

[安裝與 T3 設定](docs/smart-auto-install.zh-TW.md) · [完整調度規則](cmd/smart-auto/README.zh-TW.md) · [安全與排錯](docs/smart-auto-security.zh-TW.md) · [Gemini Web](tools/gemini-web/README.md)

## 同一段對話，四種任務

| 你輸入的訊息 | 推理強度 | 選擇原因 |
| --- | --- | --- |
| `什麼是程式碼審查？` | Low | 只需要解釋概念，優先沿用可用的上一個模型 |
| `請規劃登入流程` | XHigh | 需要先設計方案 |
| `開始實作登入流程，加上測試` | Medium | 進入開發階段，工具續接通常沿用原模型 |
| `請審查這次的修改` | XHigh | 針對實際變更做審查 |

一般任務由 Astra、Opus、Neon 處理。`摘要這篇文章` 這類純資料工作也可使用 Terra、Hydrogen。`搜尋並修改程式` 則歸為 Medium 開發任務。分類也參考規劃模式、程式碼區塊、附件、路徑與工具使用情形。

支援 Responses 串流的客戶端會在開頭看到實際選擇，例如 `🧭 Smart Auto → Astra · reasoning: xhigh`。

## 為什麼有時換模型，有時不換？

以下假設只有 Astra 與 Opus 可用。每列接續上一列，數字為示意，可對照[調度測試](cmd/smart-auto/quota_test.go)。

| 新回合 | 當下額度 | 選擇 |
| --- | --- | --- |
| 實作功能 | Astra 週剩 91%，Opus 週剩 26%，都未接近重置 | **Astra**，優先消耗剩餘比例較高的一方 |
| 快問 HTTP 是什麼 | Opus 週額度再 4 小時重置 | **Astra**，Low 優先維持對話黏著 |
| 繼續開發 | Opus 仍在週重置前 6 小時內 | **Opus**，先使用即將重置的額度 |
| 規劃架構 | Astra 的 5 小時額度剩 4%，再 20 分鐘重置 | **Astra**，兩者都接近重置，選較早者 |
| 快問 TCP 是什麼 | Astra 的 5 小時額度已用完 | **Opus**，額度用盡優先排除 |

5 小時額度看最後 **30 分鐘**，週額度看最後 **6 小時**。沒有即將重置的額度時，優先使用週剩餘比例最高者。週額度未知時以 50% 參與排序，紀錄仍顯示 `unknown`。只啟用你願意分享對話內容的供應商。

## 手動控制

一般模式下，在訊息開頭指定強度即可繼續自動選模，例如 `/low 修正錯字`、`/medium 修復登入錯誤`、`/xhigh 審查權限設計`。規劃模式與 `smart-review` 固定使用 XHigh。

Gemini Web 是實驗性選配，自動轉送預設關閉。安裝並登入後，用 `gw: 什麼是光合作用？` 開始，再用 `gw: 那葉綠素呢？` 續問。`nogw:` 跳過網頁直通，問題仍會交給一般模型。請勿向網頁傳送機密。

本專案從原作者 router-for-me 的 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 複製並修改。
