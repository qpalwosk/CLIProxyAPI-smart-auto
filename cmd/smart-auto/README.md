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
- Short questions and light tasks use Low. Development and ambiguous requests
  default to Medium. Recognized edits and shell calls promote automatic Low
  to Medium on the following tool round. An explicit `/low` stays Low.
- Astra, Opus and Neon handle general tasks. Terra and Hydrogen are eligible
  for research and summaries. New research sessions give these two a bonus
  of 1.0. Web tools alone can identify a light research turn. The plugin
  sees tool history only after the call and cannot enforce tool permissions.

Only available credentials and registered models participate. A stable
session header or prompt cache key enables affinity. Up to 4096 bindings
survive restarts in `~/Library/Application Support/CLIProxyAPI/smart-auto-sessions.json`
(mode 0600). The file contains hashed keys, model IDs, task settings and expiry.
Bindings expire after 12 hours of inactivity. Tool continuations keep their
model unless a full conversation allows promotion from research to work.
An unavailable locked model stops the chain. Affinity does not guarantee a
provider cache hit. Enable only providers allowed to receive the conversation.

Base scores add affinity (40%), remaining quota (35%), recent success (15%)
and speed (10%). These weights do not specify traffic shares. A model other
than the current one loses 0.15 below 25% and is excluded below 10%. At zero
the credential is excluded even for the current model. A 429 or 5xx suppresses
the affected model for 30 seconds. The host chooses the actual credential.

Codex and Claude quota comes from primary/secondary and 5h/7d response
headers. Every five minutes the plugin runs `~/.local/bin/agy login --status`
and `agy usage --json`. Only the matching OAuth account receives the Gemini
quota. Both Neon and Hydrogen share the smaller remaining fraction of the
Gemini weekly and five-hour windows. Missing windows never count as full.
The host still selects the actual account.
Readings expire after 15 minutes or at the next reported Antigravity reset,
whichever comes first. Failed polls leave the previous expiry unchanged.
Missing or stale readings use a neutral 0.5. Restarting clears quota and health
observations. Polls do not invoke inference or replay requests. Fresh
turn logs show the available quota readings or `unknown`. Route logs include
the task, model, effort and affinity result. If there is no eligible model,
the host returns `model_not_found`.

The local installation keeps the original settings under the application's
before-smart-auto directory. To roll back, remove the plugin config from the
live YAML, restore the proxy model configuration and favorites from the backup
and restart the launch agent. Preserve any later edits and OAuth credentials.

[繁體中文變更紀錄與部署說明](README.zh-TW.md)
