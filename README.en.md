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

Suppose only Astra and Opus are available. Each row continues the same conversation. The numbers illustrate the [routing tests](cmd/smart-auto/quota_test.go).

| New turn | Quota at that point | Decision |
| --- | --- | --- |
| Implement a feature | Astra has 91% of its week left, Opus has 26%. Neither reset is close. | **Astra** has more weekly quota left. |
| What is HTTP? | Opus now resets in 4 hours. | **Astra** stays on this Low turn because it was the last model. |
| Continue development | Opus is still within 6 hours of its weekly reset. | **Opus** can use quota before it resets. |
| Plan the architecture | Astra has 4% left in its five-hour window and resets in 20 minutes. | **Astra** resets sooner than Opus. |
| What is TCP? | Astra has exhausted its five-hour quota. | **Opus** takes over because Astra is ineligible. |

A reset gets priority in the final **30 minutes** of a five-hour window or **6 hours** of a weekly window. Otherwise, after Low affinity, the highest weekly remaining percentage wins. Missing weekly readings rank at 50% and appear as `unknown` in logs. Enable only providers you trust with the conversation.

## Manual controls

In normal mode, set the effort while keeping automatic model selection with `/low Fix typos`, `/medium Fix login errors`, or `/xhigh Review access controls`. Plan mode and `smart-review` always use XHigh.

Gemini Web is experimental and optional. Automatic forwarding is off by default. After setup and sign-in, try `gw: What is photosynthesis?` followed by `gw: What about chlorophyll?` in the same T3 conversation. `nogw:` skips the web shortcut and still sends the request through regular model routing. Keep sensitive information out of web prompts.

Based on [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) by router-for-me.
