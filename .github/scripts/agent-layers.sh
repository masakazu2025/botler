#!/usr/bin/env bash
# botler の Agent のパッケージが、layers.txt に書いた向きだけを import しているかを確かめる（#104）。
# go110.sh から、一時の GOPATH に写した agent/src のフォルダで呼ぶ（GOPATH・GOOS は go110.sh が決める）。
#
# 使い方：bash agent-layers.sh <go のパス> [layers.txt のパス]
#   layers.txt（省くと今のフォルダの layers.txt）を読む。1 行が「パッケージ: import してよいパッケージ ...」。# から後は無視する
#   見るのは botler/agent/src の中どうしの import だけ（標準ライブラリは見ない）。テストの import も見る
#   layers.txt にないパッケージと、書いていない向きは、すべて失敗にする
set -euo pipefail

go=${1:-go}
layers=${2:-layers.txt}

if [ ! -f "$layers" ]; then
  echo "agent: $layers がない" >&2
  exit 1
fi

# パッケージごとに「パッケージ import import ...」の 1 行を出す（Imports・TestImports・XTestImports）
"$go" list -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./... |
  awk -v layers="$layers" '
    BEGIN {
      while ((getline line < layers) > 0) {
        sub(/\r$/, "", line)
        sub(/#.*/, "", line)
        if (line ~ /^[ \t]*$/) continue
        n = index(line, ":")
        if (n == 0) { printf "layers.txt の書き方が違う（: がない）：%s\n", line > "/dev/stderr"; bad = 1; continue }
        pkg = substr(line, 1, n - 1); gsub(/[ \t]/, "", pkg)
        known[pkg] = 1
        m = split(substr(line, n + 1), deps, /[ \t]+/)
        for (i = 1; i <= m; i++) if (deps[i] != "") allow[pkg, deps[i]] = 1
      }
    }
    {
      pkg = $1
      if (!(pkg in known)) { printf "layers.txt にないパッケージ：%s\n", pkg > "/dev/stderr"; bad = 1; next }
      for (i = 2; i <= NF; i++) {
        dep = $i
        if (dep == pkg || (dep != "botler/agent/src" && index(dep, "botler/agent/src/") != 1)) continue
        if (seen[pkg, dep]++) continue
        if (!((pkg, dep) in allow)) { printf "許していない import：%s → %s（layers.txt にない）\n", pkg, dep > "/dev/stderr"; bad = 1 }
      }
    }
    END { exit bad }
  '
echo "agent: import の向きが layers.txt に合っている"
