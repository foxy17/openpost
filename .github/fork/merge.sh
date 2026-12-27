#!/usr/bin/env bash
# Merge an OpenPost release into the checked-out branch without committing.
# Every job that repeats this merge gets the same tree. Prints conflicted files.
set -euo pipefail
version="$1"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
git config user.name "openpost-fork"
git config user.email "openpost-fork@users.noreply.github.com"
git fetch -q --no-tags https://github.com/getopenpost/openpost.git "+refs/tags/$version:refs/tags/$version"
if git merge-base --is-ancestor "$version^{commit}" HEAD; then exit 0; fi
git merge -q --no-ff --no-commit "$version" >&2 || true
[[ -f "$(git rev-parse --git-path MERGE_HEAD)" ]]
# The project's own CI, release and deployment jobs never run here.
find .github/workflows -type f ! -name 'fork-*.yml' -print0 |
  xargs -0 -r git rm -qf --ignore-unmatch -- >&2
git diff --name-only --diff-filter=U
