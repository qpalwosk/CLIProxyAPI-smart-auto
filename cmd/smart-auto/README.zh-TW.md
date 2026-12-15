# Smart Auto 1.3.0

這個分支以 CLIProxyAPI v8.1.27 為基礎。調度外掛與測試位於 `cmd/smart-auto`。Gemini Web 直通功能位於 `internal/geminiweb`，由 Responses HTTP 處理器呼叫。外掛在代理程序內執行，不需另一個路由服務。T3 可同時保留原生直連與代理兩個 Provider。

## 2026-12-15 變更紀錄

- 1.0 加入 `smart-auto` 和 `smart-review`。手動選擇上游模型時，外掛不介入。
- 1.1 依使用者當前訊息、工具、附件、程式碼及規劃模式分類，略過 T3 交接文字。保留 12 小時對話黏著性。從 Codex 與 Claude 回應標頭讀取額度。
- 1.2 嘗試以 AICode 查詢 Gemini 額度。該介面曾回傳與 CLI 不符的 100%，1.2.1 停止以此數字提高選模分數。
- 1.3 改用 `agy login --status` 核對帳號，每 5 分鐘讀取 `agy usage --json`。Neon 與 Hydrogen 共用 Gemini 群組的每週和 5 小時額度，取較低值。查詢不呼叫推理模型。

## 選模方式

規劃及審查使用 XHigh，開發和除錯使用 Medium，快速問答及輕量工作使用 Low。一般任務由 Astra、Opus、Neon 處理，資料蒐集與摘要可優先選用 Terra、Hydrogen。新一輪會考慮對話黏著性 40%、剩餘額度 35%、近期成功率 15%、速度 10%。這些比例是分數權重。額度資料最長保留 15 分鐘。資料不完整時採中性分數，若唯一已知的 Gemini 額度低於 50%，仍採用該較低值。詳細門檻見 [README](README.md)。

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

本機 `smart-auto` 透過已驗證的 `POST /v1/responses` 使用。訊息以 `gw:`、`Gemini Web：` 或 `Gemini Web demo:` 開頭即可。僅限公開純文字，每次開新對話，最多 8000 字。只傳送前綴後的問題給 Google，請勿提供機密。常見密鑰格式會被擋下，無法偵測所有個資。Google 可能保留問題。網頁回答與網址未經驗證。

代理直接回傳網頁回答，略過模型路由與二次摘要。`X-Local-Route` 為 `gemini-web`，usage 的零只代表這次未呼叫代理上游模型。其他回合若攜帶先前回答，仍可能計入輸入。沒有前綴、手動指定模型、非本機或非 Responses HTTP 請求仍走原本流程。連線或送出失敗不會自動轉交其他模型。建議在獨立對話連續使用直通模式。

本機須有 `~/.t3/tools/gemini-web/browser.mjs` 與已安裝的相依套件，Chrome 使用 `127.0.0.1:9222`。主程式須另外編譯，預設未設定 NodePath 時此功能停用。

```sh
go test ./internal/geminiweb ./cmd/smart-auto ./sdk/api/handlers/openai
go build -ldflags '-X main.Version=v8.1.27-local-gw -X github.com/router-for-me/CLIProxyAPI/v8/internal/geminiweb.NodePath=/opt/homebrew/bin/node' -o cli-proxy-api-gw ./cmd/server
```
