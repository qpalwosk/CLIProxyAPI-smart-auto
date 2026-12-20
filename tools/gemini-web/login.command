#!/bin/sh
set -eu
profile="$HOME/Library/Application Support/T3 Gemini Web/Chrome"
mkdir -p -m 700 "$profile"
exec open -na 'Google Chrome' --args --user-data-dir="$profile" --no-first-run --no-default-browser-check https://gemini.google.com/app
