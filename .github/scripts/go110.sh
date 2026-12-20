#!/usr/bin/env bash
# botler の Agent を Go 1.10 で確かめる。XP で動く実行ファイルを作れるのは Go 1.10 まで。
# Go 1.10 にはモジュールがないので、agent を一時の GOPATH（src/botler/agent）に写し、その中の agent/src で実行する。
# CI（agent の go110）とローカルで同じものを使う。
#
# 使い方（リポジトリの根で）：bash .github/scripts/go110.sh [--short]
#   GO110 に Go 1.10 の go のパスを渡す（ないときは PATH の go）
#   --short は、対話できるデスクトップの画面が要るテスト（testing.Short() で飛ばすもの）を外す
#
# 実行すること：gofmt（Go 1.10 のもの）・import の向き（agent-layers.sh）・go vet・go test と go build（32 ビットと 64 ビットの両方）
# go test は -cover を付け、パッケージごとのカバレッジを出す（agent/docs/coding.md の合格ライン）
set -euo pipefail

go=${GO110:-go}
short=""
[ "${1:-}" = "--short" ] && short="-short"

if ! "$go" version | grep -q ' go1\.10[. ]'; then
  echo "Go 1.10 ではない：$("$go" version)。GO110 に Go 1.10 の go のパスを渡す" >&2
  exit 1
fi

scripts=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dest="$work/src/botler"
mkdir -p "$dest"
# git が追う・追える（.gitignore にない）ファイルだけを写す。消したファイルは飛ばす
git ls-files -co --exclude-standard -- agent | while IFS= read -r f; do
  [ -e "$f" ] && printf '%s\n' "$f"
done | tar -cf - -T - | tar -xf - -C "$dest"

cd "$dest/agent/src"
export GOPATH="$work" GOOS=windows CGO_ENABLED=0

dirs=$("$go" list -f '{{.Dir}}' ./... 2>/dev/null || true)
if [ -z "$dirs" ]; then
  echo "agent: Go のコードがまだないので、確かめない"
  exit 0
fi

# shellcheck disable=SC2086  # フォルダの一覧を引数に分ける
unformatted=$("$("$go" env GOROOT)/bin/gofmt" -l $dirs)
if [ -n "$unformatted" ]; then
  echo "Go 1.10 の gofmt に合っていない（gofmt -w で直す）：" >&2
  echo "$unformatted" >&2
  exit 1
fi

bash "$scripts/agent-layers.sh" "$go" "$dest/agent/layers.txt"

for arch in amd64 386; do
  echo "== GOARCH=$arch"
  GOARCH=$arch "$go" vet ./...
  GOARCH=$arch "$go" build ./...
  # shellcheck disable=SC2086  # -short は付けないときに空
  GOARCH=$arch "$go" test -cover $short ./...
done
echo "agent: Go 1.10 で gofmt・vet・build・test が通った（amd64・386）"
