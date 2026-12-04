#!/usr/bin/env bash
# Tags a release when a commit dates the changelog.
#
#   scripts/release-tag.sh [--dry-run] <sha>
#
# Run it in a clone that has the full history and the tags. It reads the first
# "## " heading of CHANGELOG.md at <sha> that is not "## Unreleased" and, in
# this order:
#   - skips (exit 0, "skip: ...") when the tag for that version exists, when
#     there is no such heading or it is not a version, or when <sha> is not the
#     oldest first-parent commit that gained the heading;
#   - fails, naming the heading, when it is not "## vX.Y.Z — YYYY-MM-DD" or its
#     version is not above the highest vX.Y.Z tag;
#   - otherwise creates the annotated tag vX.Y.Z on <sha> and prints "tag vX.Y.Z".
# --dry-run prints "tag vX.Y.Z" and creates nothing. The caller pushes the tag.
set -euo pipefail

dry=0
if [ "${1:-}" = "--dry-run" ]; then
  dry=1
  shift
fi
sha=${1:?usage: release-tag.sh [--dry-run] <sha>}
sha=$(git rev-parse --verify "$sha^{commit}")

# The heading that decides the version is the first "## " line that is not
# "## Unreleased", so a fresh Unreleased section may sit above a dated one.
heading=$(git show "$sha:CHANGELOG.md" | grep '^## ' | grep -v -m1 '^## Unreleased[[:space:]]*$' || true)
heading=${heading%$'\r'}

if [ -z "$heading" ]; then
  echo "skip: the changelog has no version heading (only Unreleased, if anything)"
  exit 0
fi
case "$heading" in
  "## v"*) ;;
  *) echo "skip: the changelog top is not a version heading"; exit 0 ;;
esac

re='^## v([0-9]+\.[0-9]+\.[0-9]+) — ([0-9]{4}-[0-9]{2}-[0-9]{2})$'
if [[ "$heading" =~ $re ]]; then
  version=${BASH_REMATCH[1]}
  if git rev-parse -q --verify "refs/tags/v$version" >/dev/null; then
    echo "skip: tag v$version exists"
    exit 0
  fi
fi

# The commit that dated the changelog is the oldest first-parent commit that
# gained this heading, so squash, merge and rebase merges all find the commit
# that was tested.
first=$(git log --first-parent --reverse -S"$heading" --format=%H -- CHANGELOG.md | head -n1)
if [ "$first" != "$sha" ]; then
  echo "skip: $sha did not introduce \"$heading\""
  exit 0
fi

if [[ ! "$heading" =~ $re ]]; then
  echo "error: the changelog heading \"$heading\" is not \"## vX.Y.Z — YYYY-MM-DD\"" >&2
  exit 1
fi
version=${BASH_REMATCH[1]}

latest=$(git tag -l 'v[0-9]*.[0-9]*.[0-9]*' | sed -n '/^v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*$/p' | sort -V | tail -n1)
if [ -n "$latest" ] && [ "$(printf '%s\n%s\n' "${latest#v}" "$version" | sort -V | tail -n1)" != "$version" ]; then
  echo "error: \"$heading\" is not above the latest tag $latest" >&2
  exit 1
fi

if [ "$dry" = 1 ]; then
  echo "tag v$version"
  exit 0
fi
git -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
  tag -a "v$version" -m "v$version" "$sha"
echo "tag v$version"
