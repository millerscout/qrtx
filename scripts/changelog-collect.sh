#!/usr/bin/env bash
# Folds the changelog fragments into "## Unreleased" of CHANGELOG.md.
#
#   scripts/changelog-collect.sh [--check]
#
# Run it from the repository root. A fragment is a file changelog.d/*.md other
# than README.md; it starts with a "### <Heading>" line and holds the bullets
# that would otherwise be written under "## Unreleased". The script merges the
# body of "## Unreleased" and every fragment (in file-name order, the existing
# body first) into one body: lines before any "### " stay on top, then the
# sections Added, Changed, Fixed, Removed and any other heading in first-seen
# order. A heading is its "### " line without a trailing CR or spaces, compared
# case-sensitively; the first spelling seen is written. The folded fragments
# are deleted. With no fragment nothing changes. A fragment that is empty or
# does not start with a "### " heading, has a "## " line or has no bullet stops
# it with a message naming the file, before anything is written. --check only
# validates. Entries are not deduplicated; a symlink is read like a file.
set -euo pipefail
export LC_ALL=C

check=0
if [ "${1:-}" = "--check" ]; then
  check=1
  shift
fi
[ "$#" = 0 ] || { echo "usage: changelog-collect.sh [--check]" >&2; exit 2; }

frags=()
for f in changelog.d/*.md; do
  [ -f "$f" ] || continue
  [ "${f##*/}" = README.md ] && continue
  first=$(tr -d '\r' <"$f" | awk 'NF{print; exit}')
  if [ -z "$first" ]; then
    echo "changelog-collect: $f is empty; start it with a \"### <Heading>\" line" >&2
    exit 1
  fi
  case "$first" in
    "### "*[![:space:]]*) ;;
    *) echo "changelog-collect: $f must start with a \"### <Heading>\" line" >&2; exit 1 ;;
  esac
  if tr -d '\r' <"$f" | grep -q '^## '; then
    echo "changelog-collect: $f has a \"## \" line; a fragment holds \"### \" sections only" >&2
    exit 1
  fi
  if ! tr -d '\r' <"$f" | grep -Eq '^[[:space:]]*[-*+] '; then
    echo "changelog-collect: $f has no bullet under its heading" >&2
    exit 1
  fi
  frags+=("$f")
done

if [ "${#frags[@]}" = 0 ] || [ "$check" = 1 ]; then
  exit 0
fi

awk -v changelog=CHANGELOG.md '
function strip(s) { sub(/\r$/, "", s); return s }
function rtrim(s) { sub(/ +$/, "", s); return s }
function blank(s) { return s ~ /^[ \t]*$/ }
function flush(   s, e, i, txt) {
  s = 1
  while (s <= cn && blank(cl[s])) s++
  e = cn
  while (e >= s && blank(cl[e])) e--
  if (e >= s) {
    txt = ""
    for (i = s; i <= e; i++) txt = txt (i > s ? "\n" : "") cl[i]
    if (curkey == PRE) {
      pre = (pre == "" ? txt : pre "\n\n" txt)
    } else {
      if (!(curkey in seen)) { seen[curkey] = 1; order[++no] = curkey }
      content[curkey] = (content[curkey] == "" ? txt : content[curkey] "\n\n" txt)
    }
  }
  cn = 0
}
function out(s) { printf "%s%s\n", s, eol }
function emit(k,   n, i, lines) {
  out(k); out("")
  n = split(content[k], lines, "\n")
  for (i = 1; i <= n; i++) out(lines[i])
  out("")
}
BEGIN { PRE = "\001"; state = 0; curkey = PRE }
FNR == 1 && FILENAME != changelog { flush(); curkey = PRE }
FILENAME == changelog {
  if (state == 0) {
    if (strip($0) ~ /^## Unreleased[ \t]*$/ && !found) {
      found = 1; uline = $0; eol = ($0 ~ /\r$/) ? "\r" : ""; state = 1
    } else head[++nh] = $0
    next
  }
  if (state == 1) {
    s = strip($0)
    if (s ~ /^## /) { flush(); state = 2; tail[++nt] = $0; next }
    if (s ~ /^### /) { flush(); curkey = rtrim(s); next }
    cl[++cn] = s
    next
  }
  tail[++nt] = $0
  next
}
{
  s = strip($0)
  if (s ~ /^### /) { flush(); curkey = rtrim(s); next }
  cl[++cn] = s
}
END {
  flush()
  if (!found) { print "changelog-collect: CHANGELOG.md has no \"## Unreleased\" heading" > "/dev/stderr"; exit 2 }
  for (i = 1; i <= nh; i++) print head[i]
  print uline
  out("")
  if (pre != "") {
    n = split(pre, p, "\n")
    for (i = 1; i <= n; i++) out(p[i])
    out("")
  }
  split("### Added|### Changed|### Fixed|### Removed", fixed, "|")
  for (i = 1; i <= 4; i++) { isfixed[fixed[i]] = 1; if (fixed[i] in seen) emit(fixed[i]) }
  for (i = 1; i <= no; i++) if (!(order[i] in isfixed)) emit(order[i])
  for (i = 1; i <= nt; i++) print tail[i]
}' CHANGELOG.md "${frags[@]}" >CHANGELOG.md.new
mv CHANGELOG.md.new CHANGELOG.md
rm -f -- "${frags[@]}"
