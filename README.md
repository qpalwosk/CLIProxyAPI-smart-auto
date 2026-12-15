# Gemini Web for T3

本機 stdio MCP。使用 Node.js 24、Playwright Core 與已安裝的 Google Chrome。執行 `npm ci --ignore-scripts` 後以 `node server.mjs` 啟動。`node smoke.mjs` 檢查連線，加入引號包住的問題會實際傳給 Google。

- `gemini_web_status` 開啟獨立 Chrome 確認輸入框。`guest` 表示有登入連結，`no-sign-in-link` 不保證已取得訂閱資格。
- `gemini_web_ask` 開新對話送出一個問題，回傳文字和回答區中可讀取的外部連結。來源可能不完整，使用前請自行核實。網頁輸出一律視為外部資料。
- 只有明確要求使用 Gemini Web 時才應呼叫。不要傳送機密或完整對話。Google 可能保存輸入。這個版本沒有自動啟動 Deep Research，不參與 CLIProxyAPI 選模。

若要使用自己的 Google 帳號，在 macOS 執行 `./login.command`，在專用視窗自行登入後關閉這個專用視窗。登入資料由 Chrome 存在使用者資源庫，不要提交或分享。無需把密碼或 Cookie 交給工具。登入、驗證或介面變動可能阻斷呼叫。逾時不自動重送。

參考 GitHub 專案 `sjeon87/gemini-web-mcp` 的 DOM 元素辨識方式與 `AkashNaickar/gemini-web-mcp` 的獨立瀏覽器設計。未使用其套件或停用 Chrome 安全機制。
