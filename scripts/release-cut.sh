#!/usr/bin/env bash
# Cuts a release from an Unreleased changelog entry.
#
#   scripts/release-cut.sh [--dry-run] <sha>
#
# Run it in a clone of main with full history, the tags and an origin remote,
# with <sha> (the commit ci passed on) checked out. It skips (exit 0,
# "skip: ...") unless origin/main and HEAD both are <sha>, CHANGELOG.md has a
# "## Unreleased" heading with a "- " bullet under it, and a version tag or
# version heading exists, and <sha> carries no tag yet (a hand-dated release
# stays with release-tag.sh). A file changelog.d/*.md (not README.md) counts as
# an entry; changelog-collect.sh folds them into Unreleased first and deletes
# them, and a bad fragment stops the run, a dry run included. Otherwise it
# dates the section as the next patch
# version, adds a fresh "## Unreleased" above it, commits "Release vX.Y.Z",
# tags that commit vX.Y.Z (annotated) and prints "cut vX.Y.Z". It never
# pushes: the caller pushes main and the tag together.
# --dry-run prints "cut vX.Y.Z" and changes nothing.
set -euo pipefail

dry=0
if [ "${1:-}" = "--dry-run" ]; then
  dry=1
  shift
fi
sha=${1:?usage: release-cut.sh [--dry-run] <sha>}
sha=$(git rev-parse --verify "$sha^{commit}")

git fetch -q origin main
if [ "$(git rev-parse origin/main)" != "$sha" ] || [ "$(git rev-parse HEAD)" != "$sha" ]; then
  echo "skip: main has moved past $sha"
  exit 0
fi

if [ -n "$(git tag --points-at "$sha")" ]; then
  echo "skip: $sha is already tagged"
  exit 0
fi

if ! grep -q '^## Unreleased[[:space:]]*$' CHANGELOG.md; then
  echo "skip: CHANGELOG.md has no \"## Unreleased\" heading"
  exit 0
fi
collect="$(dirname "${BASH_SOURCE[0]}")/changelog-collect.sh"
bash "$collect" --check # a bad fragment stops here, before any dry run prints a version
fragments=0
for f in changelog.d/*.md; do
  [ -f "$f" ] && [ "${f##*/}" != README.md ] && fragments=$((fragments + 1))
done
entries=$(awk '/^## /{ if (on) exit; on = ($0 ~ /^## Unreleased[ \t\r]*$/); next } on && /^[ \t]*[-*+] /{ n++ } END{ print n+0 }' CHANGELOG.md)
if [ "$entries" = 0 ] && [ "$fragments" = 0 ]; then
  echo "skip: Unreleased has no entry"
  exit 0
fi

re='^## v([0-9]+)\.([0-9]+)\.([0-9]+) — '
top=$(sed -n '/^## v[0-9]/{p;q;}' CHANGELOG.md)
latest=$(git tag -l 'v[0-9]*.[0-9]*.[0-9]*' | sed -n '/^v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*$/p' | sort -V | tail -n1)
base=${latest#v}
if [[ "$top" =~ $re ]]; then
  v="${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.${BASH_REMATCH[3]}"
  if [ -z "$base" ]; then
    base=$v
  elif [ "$v" != "$base" ] && [ "$(printf '%s\n%s\n' "$base" "$v" | sort -V | tail -n1)" = "$v" ]; then
    echo "skip: the heading v$v has no tag yet; release-tag must tag it first"
    exit 0
  fi
fi
if [ -z "$base" ]; then
  echo "skip: no version tag and no version heading in CHANGELOG.md to count from"
  exit 0
fi
IFS=. read -r maj min pat <<<"$base"
version="$maj.$min.$((pat + 1))"

if [ "$dry" = 1 ]; then
  echo "cut v$version"
  exit 0
fi
date=$(date -u +%Y-%m-%d)
bash "$collect" # folds the fragments into Unreleased and deletes them
awk -v h="## v$version — $date" '$0 ~ /^## Unreleased[ \t\r]*$/ && !done { cr = ($0 ~ /\r$/) ? "\r" : ""; print; print cr; print h cr; done = 1; next } { print }' CHANGELOG.md >CHANGELOG.md.new
mv CHANGELOG.md.new CHANGELOG.md
bot=(-c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com')
git add CHANGELOG.md
if [ "$fragments" != 0 ]; then
  git add -A -- changelog.d # stages the deletions of the folded fragments
fi
git "${bot[@]}" commit -q -m "Release v$version"
git "${bot[@]}" tag -a "v$version" -m "v$version"
echo "cut v$version"
