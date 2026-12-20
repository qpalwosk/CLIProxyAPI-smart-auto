#!/bin/sh
# Create a separate Codex home for a T3 provider. Leave existing homes intact.
set -eu
umask 077
root="$HOME/Library/Application Support/Smart Auto"
target="$HOME/.codex-smart-auto"
test -s "$root/client-key" || { echo 'Install Smart Auto first.' >&2; exit 1; }
mkdir "$target"
cat > "$target/config.toml" <<TOML
model_catalog_json = "$target/smart-models.json"
model = "smart-auto"
review_model = "smart-review"
model_provider = "cliproxyapi"
[model_providers.cliproxyapi]
name = "Smart Auto"
base_url = "http://127.0.0.1:8317/v1"
wire_api = "responses"
supports_websockets = false
requires_openai_auth = false
[model_providers.cliproxyapi.auth]
command = "/bin/cat"
args = ["$root/client-key"]
TOML
cat > "$target/smart-models.json" <<'JSON'
{"models":[{
  "slug":"smart-auto", "display_name":"Smart Auto", "description":"Local CLIProxyAPI routing",
  "default_reasoning_level":"medium", "supported_reasoning_levels":[],
  "shell_type":"unified_exec", "visibility":"list", "supported_in_api":true,
  "priority":1, "base_instructions":"You are a coding assistant. Follow user and project instructions.",
  "default_reasoning_summary":"none", "support_verbosity":true, "default_verbosity":"low",
  "apply_patch_tool_type":"freeform", "web_search_tool_type":"text_and_image",
  "truncation_policy":{"mode":"tokens","limit":10000}, "context_window":128000,
  "effective_context_window_percent":95, "experimental_supported_tools":[],
  "input_modalities":["text","image"], "supports_search_tool":true
}]}
JSON
echo "CODEX_HOME=$target"
