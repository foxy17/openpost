#!/usr/bin/env bash
# Merge an OpenPost release into the checked-out branch without committing.
# Every job that repeats this merge gets the same tree. Prints conflicted files.
set -euo pipefail
version="$1"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
git config user.name "openpost-fork"
git config user.email "openpost-fork@users.noreply.github.com"
fetch_tag() {
  git fetch -q --no-tags https://github.com/getopenpost/openpost.git "+refs/tags/$1:refs/tags/$1"
}
# OpenPost sometimes rewrites its history, which gives the release we already
# have a new commit with the same files. Record that commit as merged, or every
# file changed since the rewrite point would conflict.
merged="$(git log -1 --grep '^Merge OpenPost v' --format=%H)"
if [[ -n "$merged" ]]; then
  previous="$(git log -1 --format=%s "$merged" | sed 's/^Merge OpenPost //')"
  [[ "$previous" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
  fetch_tag "$previous"
  if ! git merge-base --is-ancestor "$previous^{commit}" HEAD &&
    [[ "$(git rev-parse "$previous^{tree}")" == "$(git rev-parse "$merged^2^{tree}")" ]]; then
    git merge -q -s ours -m "chore: follow the rewritten history of OpenPost $previous" "$previous" >&2
  fi
fi
fetch_tag "$version"
if git merge-base --is-ancestor "$version^{commit}" HEAD; then exit 0; fi
git merge -q --no-ff --no-commit "$version" >&2 || true
[[ -f "$(git rev-parse --git-path MERGE_HEAD)" ]]
# The project's own CI, release and deployment jobs never run here.
find .github/workflows -type f ! -name 'fork-*.yml' -print0 |
  xargs -0 -r git rm -qf --ignore-unmatch -- >&2
git diff --name-only --diff-filter=U
