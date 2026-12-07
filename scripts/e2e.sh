#!/bin/sh
# End-to-end smoke test: add a comment in a real PTY and produce a dry-run prompt.
set -eu

repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT INT TERM

git -C "$repo" init -q
git -C "$repo" config user.email ci@example.com
git -C "$repo" config user.name CI
printf 'hello\n' > "$repo/a.txt"
git -C "$repo" add a.txt
git -C "$repo" commit -qm init
printf 'hello\nworld\n' > "$repo/a.txt"

binary=$(pwd)/bin/nitpick
test -x "$binary"

{
  sleep 1
  printf 'c'
  sleep 0.4
  printf 'ci comment'
  sleep 0.4
  printf '\n'
  sleep 0.4
  printf 'sq'
  sleep 0.4
} | timeout 30 script -qec "cd '$repo' && '$binary' --source working-tree --dry-run" "$repo/e2e.log" >/dev/null

grep -q '"body": "ci comment"' "$repo/.nitpick/review.json"
grep -q 'Dry run' "$repo/e2e.log"
grep -q 'a.txt:2' "$repo/e2e.log"

# CLI surface: every command runs without contacting an agent or GitHub.
"$binary" --version | grep -q '^nitpick '
"$binary" --help | grep -q 'Examples:'
"$binary" --config "$repo/no-config.toml" doctor | grep -q 'nitpick doctor'
"$binary" --config "$repo/no-config.toml" config check | grep -q 'SETTING'
"$binary" completion bash | grep -q 'complete -F'
"$binary" completion zsh | grep -q '#compdef nitpick'
"$binary" completion fish | grep -q 'complete -c nitpick'
(cd "$repo" && "$binary" --review "$repo/.nitpick/review.json" --export "$repo/export" >/dev/null)
test -f "$repo/export/export.md"
test -f "$repo/export/export.patch"
printf 'e2e ok\n'
