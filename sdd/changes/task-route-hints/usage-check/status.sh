#!/bin/sh
# Show how far each block of the usage check is: status.sh [folder holding uc-block-*]
# Reads local files only, so it spends no usage.
here=$(cd "$(dirname "$0")" && pwd)
base=${1:-$HOME}

printf '%-12s %-6s %-6s %s\n' block runs pass state
for setup in single standard advisor; do
  found=
  for dir in "$base/uc-block-$setup" "$base/uc-block-$setup"-*; do
    [ -d "$dir" ] || continue
    found=1
    summary=$dir/summary.txt
    runs=$(grep -c '^run=' "$summary" 2>/dev/null)
    pass=$(grep -c '^run=.* test=pass' "$summary" 2>/dev/null)
    if grep -q '^block void' "$summary" 2>/dev/null; then
      state=void
    elif grep -q '^end=' "$summary" 2>/dev/null; then
      state=finished
    else
      state='running or stopped'
    fi
    if [ "${runs:-0}" -gt 0 ]; then
      state="$state; $(python3 -I "$here/meter.py" "$dir" 2>&1)"
    fi
    printf '%-12s %-6s %-6s %s\n' "${dir##*/uc-block-}" "${runs:-0}/45" "${pass:-0}" "$state"
  done
  [ -n "$found" ] || printf '%-12s %-6s %-6s %s\n' "$setup" 0/45 - 'not started'
done
