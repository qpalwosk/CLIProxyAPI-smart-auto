# Local smart-auto plugin

Built for CLIProxyAPI v8.1.27 on macOS arm64. The C ABI bridge is adapted from
the repository's claude-web-search-router example. No extra server or classifier
model is required. Keep the plugin directory private. It runs native code in the
host process.

From the repository root, use Go 1.26.10 or newer and a C compiler.

```sh
go test -race ./cmd/smart-auto
go vet ./cmd/smart-auto
go build -buildmode=c-shared -o /tmp/smart-auto.dylib ./cmd/smart-auto
```

Routing policy is set under plugins.configs.smart-auto in config.yaml. Use
policy to pick balanced, sticky, reset-first, even, or preferred, or rank for a
custom order. provider-order, exclude-providers, reserve-percent,
short-reset-minutes, and week-reset-hours tune the choice. The host reloads the
section through plugin.reconfigure, so edits apply without a restart. An
invalid section keeps the previous policy. See the
[policy guide](../../README.en.md#switching-the-routing-policy) and policy.go.

Install the dylib as smart-auto.dylib in the configured plugins directory and
restart CLIProxyAPI. Replace the dylib atomically, never truncate a loaded file.
Enable plugins and set plugins.configs.smart-auto.enabled to true. Keep
smart-auto and smart-review reserved. Do not register upstream aliases with
these names. The T3 Codex provider uses its own local catalog, since these
virtual routes do not appear in the upstream model list.

Only `smart-auto` and the internal `smart-review` route are handled. Manual model
requests pass through. Local rules examine the latest user turn, collaboration
mode, attachments, code fences, paths, message length, tool names and English
and Chinese phrasing. Known T3 handoff and agent instruction wrappers are
skipped. Tool output text does not set the tier.

- Plan mode and `smart-review` select XHigh. In normal mode, a leading `/low`,
  `/mid`, `/medium` or `/xhigh` selects the tier. `[plan]` and `[review]` also
  request XHigh. The client must forward these prefixes as message text.
- Short questions and light edits use Low. Development, research summaries, and ambiguous requests
  default to Medium. Recognized edits and shell calls promote automatic Low or research turns
  to Medium work on the following tool round. An explicit `/low` stays Low.
- Astra, Opus 5.6 and Neon handle general tasks. Sonnet 5.6 and Helium are eligible
  for research and summaries. These two win research ties after quota ranking. Web tools alone can identify a research turn. The plugin
  sees tool history only after the call and cannot enforce tool permissions.

Only available credentials and registered models participate. A stable
session header or prompt cache key enables affinity. Up to 4096 bindings
survive restarts in `~/Library/Application Support/CLIProxyAPI/smart-auto-sessions.json`
(mode 0600). The file contains hashed keys, model IDs, task settings and expiry.
Bindings expire after 12 hours of inactivity. Tool continuations keep their
model unless a full conversation allows promotion from research to work.
An unavailable locked model stops the chain. Affinity does not guarantee a
provider cache hit. Enable only providers allowed to receive the conversation.

Low turns prefer their eligible previous model. Otherwise, prioritize the
nearest reported reset within 30 minutes for a five-hour window or six hours
for a weekly window. Then maximize weekly remaining fraction across providers.
Resolve ties by research specialization, affinity, recent success and speed,
then rotation. Zero in either window always excludes a credential. Below 10%
reserve that window for imminent resets, sticky Low turns or locked tool calls.
A 429 or 5xx suppresses the affected model for 30 seconds.

Codex and Claude quota comes from primary/secondary and 5h/7d response
headers. Every five minutes the plugin runs `~/.local/bin/agy login --status`
and `agy usage --json`. Only the matching OAuth account receives the Gemini
quota. Both Neon and Helium share both Gemini windows, and Opus 5.6 and Sonnet 5.6 share both Claude windows. Missing windows never count as full.
The host still selects the actual account.
Readings expire after 15 minutes or at each window’s reported reset,
whichever comes first. Failed polls leave the previous expiry unchanged.
Missing or stale weekly readings rank at 0.5. Unknown reset times have no priority. Restarting clears quota and health
observations. Polls do not invoke inference or replay requests. Fresh
turn logs show the available quota readings or `unknown`. Route logs include
the task, model, effort and affinity result. If there is no eligible model,
the host returns `model_not_found`.

[Installation and T3 setup (Traditional Chinese)](../../docs/smart-auto-install.zh-TW.md) · [Routing rules (Traditional Chinese)](README.zh-TW.md)
