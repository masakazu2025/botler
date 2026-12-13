#!/usr/bin/env bash
# Server の確かめ。リポジトリの根で `bash .github/scripts/server.sh`。
# 依存は uv が server/.venv に入れる（uv が PATH にあること）。
set -euo pipefail
uv run --project server ruff check server
uv run --project server ruff format --check server
uv run --project server pytest server
