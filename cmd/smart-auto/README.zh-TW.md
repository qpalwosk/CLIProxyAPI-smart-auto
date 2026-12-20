# Smart Auto 1.4.0

這個分支以 CLIProxyAPI v8.1.27 為基礎。調度外掛與測試位於 `cmd/smart-auto`。Gemini Web 直通功能位於 `internal/geminiweb`，由 Responses HTTP 處理器呼叫。外掛在代理程序內執行，不需另一個路由服務。T3 可同時保留原生直連與代理兩個 Provider。

## 2026-12-15 變更紀錄

- 1.0 加入 `smart-auto` 和 `smart-review`。手動選擇上游模型時，外掛不介入。
- 1.1 依使用者當前訊息、工具、附件、程式碼及規劃模式分類，略過 T3 交接文字。保留 12 小時對話黏著性。從 Codex 與 Claude 回應標頭讀取額度。
- 1.2 嘗試以 AICode 查詢 Gemini 額度。該介面曾回傳與 CLI 不符的 100%，1.2.1 停止以此數字提高選模分數。
- 1.3 改用 `agy login --status` 核對帳號，每 5 分鐘讀取 `agy usage --json`。Neon 與 Hydrogen 共用 Gemini 群組的每週和 5 小時額度，取較低值。查詢不呼叫推理模型。

## 選模方式

規劃及審查使用 XHigh，開發和除錯使用 Medium，快速問答及輕量工作使用 Low。一般任務由 Astra、Opus、Neon 處理，資料蒐集與摘要在額度條件相同時可優先選用 Terra、Hydrogen。1.4 起依下列順序選模。

1. 工具執行中維持原模型。Low 新回合優先沿用可用的原模型。
2. 其餘先用即將重置的額度。5 小時額度看最後 30 分鐘，週額度看最後 6 小時，同時符合時先選較早重置者。
3. 再選週剩餘比例最高的供應商，讓週使用率逐漸接近。平手時依序比較輕量模型適用性、黏著性、成功率與速度，最後輪替。

兩個額度分開記錄，任一用盡即排除。剩不到 10% 的時段保留給該時段即將重置、Low 黏著或工具續接的情況。每筆資料最多保留 15 分鐘，重置後失效。週額度未知時以 50% 排序，紀錄仍顯示 unknown。重置時間未知時不給優先權。Codex 與 Claude 依實際回應標頭更新，沒有額外模型請求。Gemini Web 直通維持原規則。

## 重建與部署

在 macOS arm64 安裝 Go 1.26.10 和 C 編譯器，從儲存庫根目錄執行下列指令。Antigravity CLI 須位於 `~/.local/bin/agy`，並登入與代理相同的帳號。

```sh
set -e
go vet ./cmd/smart-auto
go test -race -count=1 ./cmd/smart-auto
D="$HOME/Library/Application Support/CLIProxyAPI"
mkdir -p "$D/smart-plugins" "$D/before-smart-auto"
stage=$(mktemp -d "$D/.build-smart-auto.XXXXXXXX")
go build -buildmode=c-shared -o "$stage/smart-auto.dylib" ./cmd/smart-auto
plugin="$D/smart-plugins/smart-auto.dylib"
if test -f "$plugin"; then
  cp -p "$plugin" "$D/before-smart-auto/smart-auto-$(date +%Y%m%d-%H%M%S).bak"
fi
mv -f "$stage/smart-auto.dylib" "$plugin"
rm -f "$stage/smart-auto.h"
rmdir "$stage"
```

上述步驟假設已安裝相容的 CLIProxyAPI。啟用外掛並把外掛目錄指向 `smart-plugins`，將 `plugins.configs.smart-auto.enabled` 設為 `true`。原機使用 `launchctl kickstart -k "gui/$(id -u)/local.cliproxyapi"` 重啟。用 `agy usage` 比對服務紀錄的 `source=agy`。回復時先把備份複製到暫存檔，再用 `mv` 取代外掛並重啟。

T3 的代理 Provider 連到本機 `127.0.0.1:8317`，需在本機模型清單加入上述兩個虛擬模型。OAuth、金鑰、T3 個人設定、對話紀錄與編譯產物均未納入本次提交。換機時須另行登入及設定。

## Gemini Web 直通模式

本機 `smart-auto` 透過已驗證的 `POST /v1/responses` 使用。手動直通可用 `gw:`、`Gemini Web：` 或 `Gemini Web demo:` 開頭。僅限公開純文字，每次最多 8000 字。只傳送前綴後的問題給 Google，請勿提供機密。常見密鑰格式會被擋下，無法偵測所有個資。Google 可能保留問題。網頁回答與網址未經驗證。

同一個 T3 對話的手動與自動直通會共用一串 Gemini Web 對話。每次只傳新問題，Gemini 會看到該串先前的訊息。追問請加 `gw:`，例如 `gw: 那桃園呢？`。`gw: /status` 查本機綁定，`gw: /reset` 解除當前綁定，下一次從新對話開始。兩個指令都不送 Google，也不會刪除 Google 上的紀錄。原對話失效時請確認 Chrome 登入帳號或重設。

macOS 透過 `/usr/bin/sqlite3` 唯讀查詢 `~/.t3/userdata/statev2.sqlite`，以 Codex Thread-Id 對應 T3 對話。找不到對應時沿用客戶端工作階段，缺少識別碼則只做單次查詢。資料庫查詢錯誤或對應不唯一時停止送出。`~/Library/Application Support/CLIProxyAPI/gemini-sessions` 以認證及對話識別碼的雜湊為檔名，只存 Gemini 對話代碼。換 API 金鑰會有獨立綁定。

代理直接回傳網頁回答，略過模型路由與二次摘要。`X-Local-Route` 為 `gemini-web`，usage 的零只代表這次未呼叫代理上游模型。其他回合若攜帶先前回答，仍可能計入輸入。手動指定模型、非本機或非 Responses HTTP 請求仍走原本流程。連線或送出失敗不會自動轉交其他模型。建議在獨立對話連續使用直通模式。

自動模式在外掛選模前比對當前單段文字的句型、長度、字元與請求結構，不呼叫模型。符合條件的簡短公開問題（例如「什麼是光合作用？」「聯發科最近一次財報，評估今年 EPS」）會直接送到 Google，附上簡短的繁體中文回答要求。自動回答會標示 Gemini Web。標頭 `X-Local-Route-Mode` 可區分 `auto` 和 `explicit`。此路徑不參與模型額度評分，也不改動對話黏著性。

自動模式不附歷史、附件、工具輸出或系統訊息。偵測到規劃模式、工具續接、指定工具、常見私人資訊或上下文指涉時保留原調度。句型判斷可能誤判，敏感任務請用 `nogw:` 開頭跳過直通（原代理仍會處理，可能選到 Neon 或 Hydrogen）。Codex 預設送出 medium，與手選 medium 無法區分，明確要求一般開發可用 `/medium`。其他非空 effort 會跳過自動直通。服務環境設定 `CLIPROXY_GW_AUTO=0` 並重啟可只保留手動直通。

本儲存庫包含 [Gemini Web 配套原始碼](../../tools/gemini-web/README.md)。換機時將 `tools/gemini-web` 複製到 `~/.t3/tools/gemini-web`，在該目錄執行 `npm ci --ignore-scripts` 和 `node --test`。

本機須有 `~/.t3/tools/gemini-web/browser.mjs` 與已安裝的相依套件，Chrome 使用 `127.0.0.1:9222`。主程式須另外編譯，預設未設定 NodePath 時此功能停用。

```sh
go test ./internal/geminiweb ./cmd/smart-auto ./sdk/api/handlers/openai
go build -ldflags '-X main.Version=v8.1.27-local-gw-auto -X github.com/router-for-me/CLIProxyAPI/v8/internal/geminiweb.NodePath=/opt/homebrew/bin/node' -o cli-proxy-api-gw ./cmd/server
```

## 思考過程標示與重試改派

`smart-auto`／`smart-review` 的 Responses 串流會在開頭插入一段推理摘要，例如 `🧭 Smart Auto → Astra · reasoning: xhigh`（只顯示暱稱，避免模型 ID 中的 xhigh 字樣與實際 reasoning 混淆），Gemini Web 直通則顯示 `Gemini Web · reasoning: none（0 token）`。這段摘要的 ID 以 `rs_smartauto_` 開頭，客戶端下一回合送回時，代理會先移除，不會轉送上游。

同一對話在兩分鐘內送出完全相同的請求，視為客戶端重試失敗的請求（例如上游 429 或本機冷卻）。外掛會讓原模型暫停一分鐘，並改派其他可用模型，避免一直黏著被限流的模型。
