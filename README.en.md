# Smart Auto

[繁體中文](README.md) · English

Select `smart-auto` once in T3. As the conversation moves from questions to planning, implementation, and review, the plugin chooses a reasoning level and an available model for each turn. Local rules make that decision without an extra inference call. Selecting an upstream model directly bypasses Smart Auto.

[Routing details](cmd/smart-auto/README.md) · [Installation and T3 setup](docs/smart-auto-install.zh-TW.md) · [Security](docs/smart-auto-security.zh-TW.md) · [Gemini Web](tools/gemini-web/README.md) · The last three guides are in Traditional Chinese.

## One conversation, four tasks

| Your message | Reasoning | Why |
| --- | --- | --- |
| `What is code review?` | Low | A short explanation can stay on the last eligible model. |
| `Create a plan for the login flow` | XHigh | The task calls for a design. |
| `Implement the plan and add tests` | Medium | Development has started. Tool calls normally stay on the same model. |
| `Review the diff` | XHigh | The task now calls for a review of the changes. |

Astra, Opus, and Neon handle general tasks. A request like `Summarize this article` can also use Terra or Hydrogen. `Search for examples and edit the code` counts as Medium development work. The classifier considers plan mode, code blocks, attachments, paths, and tool use alongside the wording.

Clients that display Responses stream summaries show the selected route at the start of the reply, for example `🧭 Smart Auto → Astra · reasoning: xhigh`.

## When does the model change?

The image shows a real quota panel. Each provider has a five-hour window and a weekly window. The right side lists what Smart Auto picks in that state, verified by `TestQuotaPanelExample` in the [routing tests](cmd/smart-auto/quota_test.go).

![Quota panel and Smart Auto picks](docs/images/smart-auto-quota.en.svg)

- **An empty window removes the provider.** Below 10% it is also skipped, unless that window resets soon or a Low turn is continuing on the same model.
- **Simple turns stay on the current model.** Low turns reuse the previous model so the conversation does not keep switching.
- **Quota about to reset goes first.** The last 30 minutes of a five-hour window and the last 6 hours of a weekly window get priority, earliest reset first.
- **Otherwise weekly quota is spent evenly.** The highest weekly remaining percentage wins. A missing weekly reading ranks at 50%.
- Neon and Hydrogen share Antigravity quota. Astra and Terra share Codex quota.

Enable only providers you trust with the conversation.

## Manual controls

In normal mode, set the effort while keeping automatic model selection with `/low Fix typos`, `/medium Fix login errors`, or `/xhigh Review access controls`. Plan mode and `smart-review` always use XHigh.

Gemini Web is experimental and optional. Automatic forwarding is off by default. After setup and sign-in, try `gw: What is photosynthesis?` followed by `gw: What about chlorophyll?` in the same T3 conversation. `nogw:` skips the web shortcut and still sends the request through regular model routing. Keep sensitive information out of web prompts.

Based on [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) by router-for-me.
