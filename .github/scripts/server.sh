#!/usr/bin/env bash
# Server の確かめ。リポジトリの根で `bash .github/scripts/server.sh`。
# PYTHON で python を差し替えられる。
set -euo pipefail
PY="${PYTHON:-python}"
"$PY" -m ruff check server
"$PY" -m ruff format --check server
"$PY" -m pytest server
