#!/usr/bin/env bash
# Decide whether an AI fix is small and safe enough to test and install.
# usage: check-fix.sh conflict|tests BASE_TREE CONFLICT_LIST
# The fix is staged. Prints the reason and fails when a person must look.
set -euo pipefail
mode="$1" base="$2" conflicts="$3"
stop() { echo "$1"; exit 1; }

mapfile -t changed < <(git diff --cached --name-only --no-renames "$base")
((${#changed[@]} > 0)) || stop "The AI changed nothing."
((${#changed[@]} <= 10)) || stop "The fix touches ${#changed[@]} files, more than 10."
lines="$(git diff --cached --numstat --no-renames "$base" | awk '{sum += ($1 == "-" ? 1000 : $1 + $2)} END {print sum + 0}')"
((lines <= 400)) || stop "The fix changes $lines lines, more than 400."

for path in "${changed[@]}"; do
  case "$path" in
    .github/* | deploy/* | scripts/* | */internal/database/* | *migration* | *.sql | */go.mod | */go.sum | package.json | */package.json | bun.lock)
      stop "The fix changes $path, which a person must review." ;;
  esac
  if [[ "$mode" == conflict ]]; then
    grep -qxF -- "$path" "$conflicts" || stop "The fix changes $path, which had no conflict."
  else
    case "$path" in
      *_test.go | *.test.ts | *.spec.ts | */testdb/* | */testdata/* | tests/*)
        stop "The fix changes the test $path instead of the code." ;;
    esac
  fi
done

if [[ "$mode" == conflict ]]; then
  while IFS= read -r path; do
    if git cat-file -e ":$path" 2>/dev/null && git show ":$path" | grep -qE '^(<<<<<<<|>>>>>>>)( |$)'; then
      stop "$path still has conflict markers."
    fi
  done < "$conflicts"
fi

# These tests protect what the fork adds.
for path in \
  apps/server/internal/services/workflows/step_options_test.go \
  apps/server/internal/services/workflows/python_test.go \
  apps/server/internal/services/workflows/comment_reply_test.go \
  apps/web/src/lib/comment-replies/panel.svelte.test.ts \
  apps/server/cmd/openpost-python-runner/runner_linux_test.go \
  apps/server/internal/platform/instagram_poll_test.go \
  apps/server/internal/platform/instagram_reel_insights_test.go \
  apps/server/internal/services/analytics/post_growth_test.go \
  apps/server/internal/services/publisher/caption_poll_test.go \
  apps/web/src/lib/components/compose/polls.test.ts; do
  git cat-file -e ":$path" 2>/dev/null || stop "The fix removes $path."
done
