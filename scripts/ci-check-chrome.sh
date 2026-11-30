#!/usr/bin/env bash
set -euo pipefail

# The Ubuntu runner also ships a Chromium snapshot, and chromedp's lookup tries
# `chromium` before `google-chrome`. Only the packaged Chrome gets Ubuntu's
# AppArmor profile for /opt/google/chrome/chrome, so the browser suite is pointed
# at it instead of being left to auto-detection.
chrome=/usr/bin/google-chrome
if [[ ! -x $chrome ]]; then
  echo "::error::$chrome is missing, and the browser tests need the runner's packaged Chrome"
  exit 1
fi
"$chrome" --version

profile_dir=$(mktemp -d)
trap 'rm -rf -- "$profile_dir"' EXIT

# Render a page in headless mode, which is what the Go suite does as well: a
# Chrome that cannot start its sandbox fails here, by name, instead of minutes
# later inside a test that can only report a browser it could not launch.
if ! dom=$(timeout --kill-after=5s 30s "$chrome" --headless \
    --user-data-dir="$profile_dir" --dump-dom 'data:text/html,<title>FoxxyCode%20Chrome%20preflight</title>' 2>&1); then
  printf '::error::headless Chrome at %s could not render:\n%s\n' "$chrome" "$dom"
  exit 1
fi
if ! grep -Fq '<title>FoxxyCode Chrome preflight</title>' <<< "$dom"; then
  printf '::error::headless Chrome at %s rendered no page:\n%s\n' "$chrome" "$dom"
  exit 1
fi

# The steps after this one run the Go browser tests against this executable.
# Outside CI the variable is printed instead, so a local run of this script tells
# the caller what to export.
if [[ -n ${GITHUB_ENV:-} ]]; then
  printf 'FOXXYCODE_UI_BROWSER=%s\n' "$chrome" >> "$GITHUB_ENV"
else
  printf 'export FOXXYCODE_UI_BROWSER=%s\n' "$chrome"
fi
