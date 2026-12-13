#!/usr/bin/env bash
# Web の確かめ。リポジトリの根で `bash .github/scripts/web.sh`。
set -euo pipefail
cd "$(dirname "$0")/../../web"
if [ ! -d node_modules ]; then npm ci; fi
npx eslint src
npx tsc --noEmit
npx vitest run
npx vite build
