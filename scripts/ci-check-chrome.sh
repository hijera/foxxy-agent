#!/usr/bin/env bash
set -euo pipefail

# The Ubuntu runner also ships a Chromium snapshot. The packaged Chrome gets
# Ubuntu's AppArmor profile for /opt/google/chrome/chrome.
chrome=/usr/bin/google-chrome
"$chrome" --version

profile_dir=$(mktemp -d)
trap 'rm -rf -- "$profile_dir"' EXIT
dom=$(timeout --kill-after=5s 30s "$chrome" --headless \
  --user-data-dir="$profile_dir" --dump-dom 'data:text/html,<title>FoxxyCode%20Chrome%20preflight</title>')
grep -Fq '<title>FoxxyCode Chrome preflight</title>' <<< "$dom"

printf 'FOXXYCODE_UI_BROWSER=%s\n' "$chrome" >> "$GITHUB_ENV"
