#!/usr/bin/env bash
# PreToolUse（Bash・PowerShell）：main の上での git commit を止める
input=$(cat)

# コマンドに「git … commit」が含まれなければ通す
if ! printf '%s' "$input" | grep -Eq '\bgit\b[^;&|"]*\bcommit\b'; then
  exit 0
fi

branch=$(git branch --show-current 2>/dev/null)
if [ "$branch" = "main" ]; then
  echo "main の上ではコミットしない。git fetch してから git switch -c <短い名前> origin/main でブランチを切る（.claude/rules/git.md）" >&2
  exit 2
fi
exit 0
