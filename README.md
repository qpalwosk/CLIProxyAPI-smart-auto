# Smart Auto

本專案從原作者 router-for-me 的 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 複製並修改。

在 T3 選擇 `smart-auto`，即可依任務和剩餘額度自動選擇模型與推理強度。選模規則在本機執行，不額外呼叫模型。手動指定模型時，Smart Auto 不介入。

| 任務 | 推理強度 | 選模方式 |
| --- | --- | --- |
| 快速問答、輕量工作 | Low | 優先沿用原模型 |
| 開發、除錯、部署 | Medium | 優先使用即將重置的額度，其次選週剩餘比例最高者 |
| 規劃、審查 | XHigh | 與 Medium 採用相同的額度規則 |

Smart Auto 在 Astra、Opus、Neon 之間調度，蒐集資料與摘要也可使用 Terra、Hydrogen。5 小時額度進入最後 30 分鐘、週額度進入最後 6 小時時，優先使用較早重置者。工具執行中維持原模型。

在訊息開頭加上 `/low`、`/medium` 或 `/xhigh` 可指定推理強度。Gemini Web 是實驗性選配，自動轉送預設關閉。用 `gw:` 在同一個 T3 對話中連續追問，或用 `nogw:` 跳過直通。

[安裝與 T3 設定](docs/smart-auto-install.zh-TW.md) · [調度規則](cmd/smart-auto/README.zh-TW.md) · [安全與排錯](docs/smart-auto-security.zh-TW.md) · [Gemini Web 設定](tools/gemini-web/README.md)
