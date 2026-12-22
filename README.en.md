# Smart Auto

[繁體中文](README.md) · English

Select `smart-auto` once in T3. As the conversation moves from questions to planning, implementation, and review, the plugin chooses a reasoning level and an available model for each turn. Local rules make that decision without an extra inference call. Selecting an upstream model directly bypasses Smart Auto.

[Routing details](cmd/smart-auto/README.md) · [Switching the policy](#switching-the-routing-policy) · [Installation and T3 setup](docs/smart-auto-install.zh-TW.md) · [Security](docs/smart-auto-security.zh-TW.md) · [Gemini Web](tools/gemini-web/README.md) · The last three guides are in Traditional Chinese.

## One conversation, four tasks

| Your message | Reasoning | Why |
| --- | --- | --- |
| `What is code review?` | Low | A short explanation can stay on the last eligible model. |
| `Create a plan for the login flow` | XHigh | The task calls for a design. |
| `Implement the plan and add tests` | Medium | Development has started. Tool calls normally stay on the same model. |
| `Review the diff` | XHigh | The task now calls for a review of the changes. |

Astra, Opus 5.6, and Neon handle general tasks. A request like `Summarize this article` uses Medium and prefers Sonnet 5.6 or Helium on quota ties. `Search for examples and edit the code` counts as Medium development work. The classifier considers plan mode, code blocks, attachments, paths, and tool use alongside the wording.

Clients that display Responses stream summaries show the selected route at the start of the reply, for example `🧭 Smart Auto → Astra · reasoning: xhigh`.

## When does the model change?

The image shows a real quota panel. Each provider has a five-hour window and a weekly window. The right side lists what Smart Auto picks in that state under the default `balanced` policy, verified by `TestQuotaPanelExample` in the [routing tests](cmd/smart-auto/quota_test.go).

![Quota panel and Smart Auto picks](docs/images/smart-auto-quota.en.svg)

- **An empty window removes the provider.** Below 10% it is also skipped, unless that window resets soon or a Low turn is continuing on the same model.
- **Simple turns stay on the current model.** Low turns reuse the previous model so the conversation does not keep switching.
- **Quota about to reset goes first.** The last 30 minutes of a five-hour window and the last 6 hours of a weekly window get priority, earliest reset first.
- **Otherwise weekly quota is spent evenly.** The highest weekly remaining percentage wins. A missing weekly reading ranks at 50%.
- Opus 5.6 and Sonnet 5.6 share Claude quota. Neon and Helium share Antigravity quota.

Enable only providers you trust with the conversation.

## Switching the routing policy

Routing rules are configurable. Change one `policy` line under `plugins.configs.smart-auto` in `config.yaml`. The proxy reloads it in about 5 seconds without a restart. This needs Smart Auto 1.6.0 or newer. Older installs must upgrade the plugin first.

```yaml
plugins:
  configs:
    smart-auto:
      enabled: true
      policy: balanced
```

| policy | Good for | Ranking order |
| --- | --- | --- |
| `balanced` (default) | Most users. Simple turns keep the model, other work spreads usage evenly | Low affinity → reset soon → weekly remaining |
| `sticky` | Prompt caching and consistency. Every turn tries to keep the model | Affinity → reset soon → weekly remaining |
| `reset-first` | Never wasting quota that is about to reset | Reset soon → Low affinity → weekly remaining |
| `even` | Equal weekly usage across providers | Weekly remaining |
| `preferred` | A favourite provider, switching only when it runs low | Low affinity → `provider-order` → reset soon → weekly remaining |

Here is how each policy handles the same quota state. The previous turn used Opus. Codex has 50% of its five-hour window and 76% of its week left, Claude has 47%, and Gemini has 13% but resets in 5 hours. These numbers differ from the image above. All 10 picks are verified by `TestPoliciesChooseDifferently` in the [policy tests](cmd/smart-auto/policy_test.go).

| Setting | Next Medium development turn | Next Low question |
| --- | --- | --- |
| `policy: balanced` | **Neon**, Gemini resets soon | **Opus**, Low affinity |
| `policy: reset-first` | **Neon** | **Neon**, reset soon ranks above affinity |
| `policy: sticky` | **Opus**, keeps the previous model | **Opus** |
| `policy: even` | **Astra**, Codex has the most weekly quota | **Astra** |
| `policy: preferred` with `provider-order: [claude]` | **Opus**, Claude is preferred | **Opus** |

All other settings live in the same section. Omitted keys use their defaults.

```yaml
    smart-auto:
      enabled: true
      policy: preferred
      provider-order: [claude, codex, antigravity]  # required by preferred
      exclude-providers: [antigravity]              # Smart Auto never picks these, manual picks still work
      reserve-percent: 10                           # skip windows below this percentage, default 10
      short-reset-minutes: 30                       # five-hour window resets soon within this, default 30
      week-reset-hours: 6                           # weekly window resets soon within this, default 6
      # rank: [reset-soon, week-left, health]       # custom order, overrides policy
```

`rank` accepts `low-sticky` (Low turns keep the previous model), `reset-soon`, `week-left` (weekly remaining percentage), `provider-order`, `lite` (research prefers Sonnet 5.6 and Helium), `sticky` (keep the previous model), and `health` (recent success rate and speed). Criteria are compared left to right, and the first one that differs decides.

Every policy keeps the current model during a tool chain and skips empty windows. An invalid section, such as a misspelled policy or `preferred` without `provider-order`, keeps the last valid policy and logs `smart-auto config ignored` with the reason. The active policy is logged as `smart-auto policy=...`.

## Manual controls

In normal mode, set the effort while keeping automatic model selection with `/low Fix typos`, `/medium Fix login errors`, or `/xhigh Review access controls`. Plan mode and `smart-review` always use XHigh.

Gemini Web is experimental and optional. Automatic forwarding is off by default. After setup and sign-in, try `gw: What is photosynthesis?` followed by `gw: What about chlorophyll?` in the same T3 conversation. `nogw:` skips the web shortcut and still sends the request through regular model routing. Keep sensitive information out of web prompts.

Based on [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) by router-for-me.
