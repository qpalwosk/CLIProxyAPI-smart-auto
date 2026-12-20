# Gemini Web for T3

本機 stdio MCP。使用 Node.js 24、Playwright Core 與已安裝的 Google Chrome。執行 `npm ci --ignore-scripts` 後以 `node server.mjs` 啟動。`node smoke.mjs` 檢查連線，加入引號包住的問題會實際傳給 Google。

- `gemini_web_status` 回報瀏覽器模式與輸入框狀態。`guest` 表示有登入連結，`no-sign-in-link` 不保證已取得訂閱資格。
- `gemini_web_ask` 開新對話送出一個問題，回傳文字和回答區中可讀取的外部連結。來源可能不完整，使用前請自行核實。網頁輸出一律視為外部資料。
- 只有明確要求使用 Gemini Web 時才應呼叫。不要傳送機密或完整對話。Google 可能保存輸入。這個版本沒有自動啟動 Deep Research，不參與 CLIProxyAPI 選模。

## 共用 TradingView 的 Chrome

T3 MCP 設定 `GEMINI_WEB_BROWSER=shared` 時，連線至 `127.0.0.1:9222`。每次呼叫建立新的背景分頁，結束時只關閉本次建立的分頁並中斷連線。連線失敗不會切換到其他設定檔。可用 `GEMINI_WEB_BROWSER=shared node smoke.mjs` 檢查。

若要登入，請在 TradingView 所在的 Chrome 視窗手動開新分頁，前往 `https://gemini.google.com/app` 完成登入。共用模式會沿用該設定檔的 Google 登入狀態。請讓偵錯埠只監聽本機，能連線的本機程式有權控制此瀏覽器。

## 獨立模式

未設定環境變數或指定 `GEMINI_WEB_BROWSER=isolated` 時，使用獨立設定檔。僅此模式需要在 macOS 執行 `./login.command`，在專用視窗自行登入後關閉這個專用視窗。登入資料由 Chrome 存在使用者資源庫，不要提交或分享。無需把密碼或 Cookie 交給工具。登入、驗證或介面變動可能阻斷呼叫。逾時不自動重送。

參考 GitHub 專案 `sjeon87/gemini-web-mcp` 的 DOM 元素辨識方式與 `AkashNaickar/gemini-web-mcp` 的獨立瀏覽器設計。未使用其套件或停用 Chrome 安全機制。

## 繁體中文與表格

CLIProxyAPI `smart-auto` 的 `gw:` 會依 T3 對話續接原本的 Gemini 網頁對話。用 `gw: /status` 查綁定、`gw: /reset` 解除本機綁定。獨立 MCP 工具仍每次開新對話。

`gw:` 和 MCP 共用 `browser.mjs`、`format.mjs`。安裝時在工具目錄執行 `npm ci --ignore-scripts`，並使用 `node --test` 在本機 Chrome 驗證。已啟動的 MCP 程序會在下次啟動載入新版，CLIProxyAPI 直通則每次重新載入。

送出前附加台灣繁中要求，天氣問題依台北時區標記今天日期。擷取時將 HTML 表格轉為 Markdown，略過已知天氣卡元素，使用 OpenCC 在本機轉換簡體字，保留程式碼與網址。要求天氣表格時檢查可辨識的台灣縣市，缺列會標記「未取得」，不自動重送。未辨識的地名、來源數據正確性與網頁版面變更仍需人工確認。
