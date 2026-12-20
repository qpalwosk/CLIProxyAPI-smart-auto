# Smart Auto 1.6.0 安裝指南

以下流程適用於 macOS Apple Silicon 的首次安裝。原專案的 Dockerfile 不含 Smart Auto 外掛或 Gemini Web。已部署的使用者請先閱讀下方升級說明。所有步驟都在自己的使用者帳號下執行。

## 1. 準備環境

安裝 Xcode Command Line Tools（執行 `xcode-select --install`）、Git、Go 1.26.10 以上及 T3 Code 使用的 Codex CLI。若使用 Homebrew，可執行 `brew install go git`。Gemini Web 另需 Google Chrome 與 Node.js 24，可用 `brew install --cask google-chrome`、`brew install node@24` 和 `export PATH="$(brew --prefix node@24)/bin:$PATH"`。安裝後確認 `go version`、`cc --version`、`codex --version`，選用網頁功能時再檢查 `node -v` 和 `npm -v`。

```sh
git clone https://github.com/qpalwosk/CLIProxyAPI-smart-auto.git
cd CLIProxyAPI-smart-auto
sh tools/install-smart-auto.sh
```

如果需要實驗性的 Gemini Web，請先讀[資料與權限說明](../tools/gemini-web/README.md)，把最後一行換成 `sh tools/install-smart-auto.sh --gemini-web`。兩種安裝方式擇一。安裝程式遇到既有目錄會停止，並且不會啟動服務或登入帳號。

## 2. 設定與登入

安裝程式建立下列目錄與設定，並產生隨機 32 位元組金鑰。`client-key` 與 `config.yaml` 都含有金鑰，請勿上傳。以下為結構示意，保留安裝程式產生的值。

```yaml
config-version: 8
server:
  host: 127.0.0.1
  port: 8317
access:
  api-keys: ["<generated locally>"]
oauth:
  auth-dir: './auths'
plugins:
  enabled: true
  dir: './plugins'
  configs:
    smart-auto:
      enabled: true
```

從儲存庫根目錄建立一個獨立的 Codex 設定目錄，再切換到安裝目錄。

```sh
sh tools/setup-smart-codex.sh
cd "$HOME/Library/Application Support/Smart Auto"
```

僅執行你有權使用且願意分享對話內容的供應商登入指令。依瀏覽器提示完成授權，至少要有一個帳戶提供[模型池](../cmd/smart-auto/router.go)中的通用模型。

```sh
./cli-proxy-api -config config.yaml -codex-login
./cli-proxy-api -config config.yaml -claude-login
./cli-proxy-api -config config.yaml -antigravity-login
```

若要讀取 Antigravity 額度，另行安裝供應商的 `agy` 到 `~/.local/bin/agy`，執行 `agy login`，以 `agy login --status` 確認與代理同帳號，再用 `agy usage --json` 確認有用量資料。未取得有效讀值時顯示 `unknown`。Gemini Web 的 Chrome 登入與這項 OAuth 各自獨立。

## 3. 啟動與驗證

每次從安裝目錄啟動，讓相對路徑指向正確的外掛與登入資料。若已經有程式使用 8317，先選另一個本機埠並同步修改 `config.yaml`、Codex 的 `base_url` 和下方測試網址。

```sh
cd "$HOME/Library/Application Support/Smart Auto"
./cli-proxy-api -config config.yaml
```

確認紀錄有 `plugin_name=smart-auto version=1.6.0` 和 `127.0.0.1:8317`。在第二個終端機執行以下檢查，預期依序為 401、200。這兩個請求不執行推理。

```sh
cd "$HOME/Library/Application Support/Smart Auto"
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8317/v1/models
printf 'Authorization: Bearer %s\n' "$(cat client-key)" | curl -H @- -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8317/v1/models
```

## 4. T3 雙 Provider

在 T3 新增一個 Codex Provider，名稱可用 `Smart Auto`，保留原本的 Provider。將新 Provider 的 Codex Home 或環境變數 `CODEX_HOME` 設為下方印出的完整路徑，選用原本的 Codex 執行檔。重新載入 Provider 後選 `smart-auto`。

```sh
printf '%s\n' "$HOME/.codex-smart-auto"
CODEX_HOME="$HOME/.codex-smart-auto" codex debug models
```

應看到 `smart-auto`。兩個虛擬路由不會自動出現在 `/v1/models`。設定腳本建立 `config.toml` 和 `smart-models.json`，使用 Responses HTTP 連到 `http://127.0.0.1:8317/v1`，以 `/bin/cat` 讀取 `client-key`，審查指定 `smart-review`。第一次在 T3 送出 `/low 回答 OK` 會使用供應商額度，請確認串流開頭有模型暱稱及 Low。可再測 `/medium`、`/xhigh`，詳見[選模規則](../cmd/smart-auto/README.zh-TW.md)。

## 5. 背景執行、升級與回復

前景執行時按 Ctrl+C 停止。若只需終端機關閉後繼續執行，可在安裝目錄使用 `umask 077` 後執行 `nohup ./cli-proxy-api -config config.yaml >service.log 2>&1 &`，以 `echo $!` 記下 PID。停止前以 `ps -p PID -o command=` 確認程序，再執行 `kill PID`。這不會在重新登入時自動啟動。

升級前先停止服務，將安裝目錄、`~/.codex-smart-auto` 及選配的 `~/.t3/tools/gemini-web` 私下備份並移至其他位置。從新版儲存庫重新安裝，逐項比對後還原自己的 `auths` 和安全設定，確保 `client-key` 與 YAML 同步。舊版若使用共用瀏覽器及自動分流，需自行明確啟用兩個選項。回復時停止新版並換回原備份。切勿直接覆寫正在載入的 dylib。

解除安裝時移除新增的 T3 Provider、停止服務、撤銷不再使用的 OAuth 授權，再移除這次建立的目錄。瀏覽器與工作階段可能由其他安裝共用，請先確認。[安全與疑難排解](smart-auto-security.zh-TW.md)
