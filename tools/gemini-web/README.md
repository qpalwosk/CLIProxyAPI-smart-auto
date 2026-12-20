# Gemini Web（實驗性選配）

透過 Playwright 操作 Chrome 的非官方網頁整合。Google 可能保存輸入並計入服務用量，網頁、驗證流程或帳號政策變動都可能導致失效。使用前請自行確認帳戶適用的條款與資料政策。僅傳公開文字，禁止傳送機密、私人對話或憑證。常見密鑰格式會被擋下，這項檢查無法辨識所有敏感資訊。網頁來源及輸出需自行核實。

## 首次登入

依照[安裝指南](../../docs/smart-auto-install.zh-TW.md)選用 `--gemini-web`。在 macOS 執行下列指令，登入後關閉該專用視窗再執行最後一行。檢查會開啟 Google 網頁，不會送出問題。

```sh
cd "$HOME/.t3/tools/gemini-web"
./login.command
node smoke.mjs
```

預設 `isolated` 使用 `~/Library/Application Support/T3 Gemini Web/Chrome`，不需要開啟偵錯埠。Chrome 自行保管登入狀態。`ready` 應為 true，`guest` 代表仍有登入連結，`no-sign-in-link` 不保證訂閱資格。不要同時讓兩個程序使用同一份設定檔。

## 在 T3 使用

選用 `smart-auto`，透過本機 Responses HTTP 送出 `gw: /status` 確認路由，再以 `gw: 什麼是光合作用？` 測試實際送出。代理會送出前綴後的單一文字問題（上限 8000 字），附上台灣繁中格式要求，天氣問題會帶上台北時區日期。只送這次問題，不附整份 T3 歷史。Google 可看到同一網頁對話的先前內容。網頁用量未知，代理回傳的零用量僅表示這次沒有呼叫其他推理 API。

- 以 `gw: 那葉綠素呢？` 在同一 T3 對話追問。自動與手動直通共用對話，瀏覽器模式各自隔離。代理唯讀查詢 `~/.t3/userdata/statev2.sqlite` 將 Codex Thread-Id 對應到 T3，找不到對應時沿用客戶端識別碼，缺少識別碼時只做單次查詢。
- `gw: /status` 查本機綁定。`gw: /reset` 解除該模式下的本機綁定，兩者都不連 Google。若要刪除雲端紀錄，請至 Google 管理。更換 Google 帳號前請先解除綁定。
- 預設僅接受明確前綴。自動模式使用本機句型判斷，可能誤送私人問題。確定接受後才在安裝目錄使用 `CLIPROXY_GW_AUTO=1 ./cli-proxy-api -config config.yaml` 啟動。移除變數並重啟即可關閉。`nogw:` 只跳過網頁，仍可能送往其他供應商。
- 進階共用模式需自行準備只監聽 `127.0.0.1:9222` 的 Chrome，在該設定檔登入 Gemini。啟動代理時加 `GEMINI_WEB_BROWSER=shared`。能連線的本機程式可控制整個瀏覽器，請勿共用含金融或私人帳戶的瀏覽器。連線失敗不會自動切換模式。舊版同時啟用共用與自動分流者可在啟動時明確設定這兩個變數。

## 獨立 MCP

直通模式不需要啟動 MCP。若只要 stdio MCP，在本目錄執行 `npm ci --ignore-scripts`、`./login.command`，完成登入並關閉視窗後執行 `node server.mjs`。`gemini_web_status` 檢查登入，`gemini_web_ask` 每次開新對話，僅在使用者明確要求時使用。此工具不執行 Deep Research。`node --test` 使用本機 Chrome 驗證表格與格式，`node smoke.mjs '公開問題'` 會實際送往 Google。

表格由 HTML 轉為 Markdown，使用 OpenCC 轉為繁中並保留程式碼和網址。台灣天氣表格缺少可辨識的縣市時，以「未取得」標示，不自動重送。

參考 `sjeon87/gemini-web-mcp` 的 DOM 辨識方式與 `AkashNaickar/gemini-web-mcp` 的獨立瀏覽器設計。
