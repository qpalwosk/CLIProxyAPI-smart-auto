#!/bin/sh
# First installation only. Never overwrite a running installation or credentials.
set -eu
umask 077
case "$#:${1-}" in
  0:|1:--gemini-web) ;;
  *) echo 'Usage: sh tools/install-smart-auto.sh [--gemini-web]' >&2; exit 2 ;;
esac
cd "$(dirname "$0")/.."
root="$HOME/Library/Application Support/Smart Auto"
web="$HOME/.t3/tools/gemini-web"
check_new() {
  if [ -e "$1" ] || [ -L "$1" ]; then echo "Already exists: $1" >&2; exit 1; fi
}
check_new "$root"
flags='-X main.Version=v8.1.27-smart-auto-1.6.0'
if [ "$#" = 1 ]; then
  check_new "$web"
  node=$(command -v node)
  case "$node" in /*) ;; *) exit 1 ;; esac
  flags="$flags -X 'github.com/router-for-me/CLIProxyAPI/v8/internal/geminiweb.NodePath=$node'"
fi
stage=$(mktemp -d "${TMPDIR:-/tmp}/smart-auto.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/plugins" "$stage/auths"
go build -buildmode=c-shared -o "$stage/plugins/smart-auto.dylib" ./cmd/smart-auto
rm "$stage/plugins/smart-auto.h"
go build -ldflags "$flags" -o "$stage/cli-proxy-api" ./cmd/server
openssl rand -hex 32 > "$stage/client-key"
cat > "$stage/config.yaml" <<YAML
config-version: 8
server:
  host: 127.0.0.1
  port: 8317
access:
  api-keys: ["$(cat "$stage/client-key")"]
oauth:
  auth-dir: './auths'
plugins:
  enabled: true
  dir: './plugins'
  configs:
    smart-auto:
      enabled: true
      policy: balanced
YAML
if [ "$#" = 1 ]; then
  mkdir -p "$(dirname "$web")"
  mkdir "$web"
  cp tools/gemini-web/*.mjs tools/gemini-web/package*.json tools/gemini-web/login.command "$web/"
  (cd "$web" && npm ci --ignore-scripts --no-audit --no-fund)
fi
mkdir -p "$(dirname "$root")"
mkdir "$root"
cp -R "$stage/." "$root/"
echo "Installed in $root. Start from that directory after provider login."
