#!/bin/sh
# Run one block of the usage check: run.sh <single|standard|advisor> <runs> <new directory>
# Uses your own Claude Code sign-in and spends your usage. Edits no user settings.
set -eu

usage() { echo "usage: run.sh <single|standard|advisor> <runs> <new directory>" >&2; exit 2; }
[ $# -eq 3 ] || usage
setup=$1 runs=$2 dir=$3
here=$(cd "$(dirname "$0")" && pwd)
task=$here/testdata/task
cap=${RUN_CAP_SECONDS:-900}

case $setup in
  single)   model=opus   advisor= ;;
  standard) model=sonnet advisor= ;;
  advisor)  model=sonnet advisor=opus ;;
  *) usage ;;
esac
case $runs in ''|*[!0-9]*|0) usage ;; esac

[ ! -e "$dir" ] || { echo "run.sh: $dir already exists" >&2; exit 1; }
parent=$(cd "$(dirname "$dir")" && pwd) || exit 1
if git -C "$parent" rev-parse --git-dir >/dev/null 2>&1; then
  echo "run.sh: $dir is inside a git repository" >&2; exit 1
fi
mkdir "$dir"
dir=$(cd "$dir" && pwd)

# Runs must use the subscription sign-in and only the settings named here.
unset ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN ANTHROPIC_BASE_URL ANTHROPIC_MODEL \
  CLAUDE_CODE_EFFORT_LEVEL CLAUDE_CODE_SUBAGENT_MODEL CLAUDE_CODE_DISABLE_ADVISOR_TOOL
if [ -n "$advisor" ]; then
  settings='{"disableAllHooks":true,"advisorModel":"'$advisor'"}'
else
  settings='{"disableAllHooks":true}'
  CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1
  export CLAUDE_CODE_DISABLE_ADVISOR_TOOL
fi
prompt=$(cat "$task/prompt.md")
summary=$dir/summary.txt
started=$(date +%s)
echo "setup=$setup model=$model effort=medium advisor=${advisor:-none} runs=$runs cap=${cap}s claude=$(claude --version) start=$(date)" | tee "$summary"

i=1
while [ "$i" -le "$runs" ]; do
  out=$dir/run-$i
  mkdir -p "$out/work"
  cp "$task/start/"* "$out/work/"
  printf 'module usagecheck\n\ngo 1.22\n' >"$out/work/go.mod"
  code=0
  run_started=$(date +%s)
  (cd "$out/work" && perl -e 'alarm shift; exec @ARGV' "$cap" \
    claude -p "$prompt" --model "$model" --effort medium \
      --output-format stream-json --verbose --include-hook-events \
      --permission-mode acceptEdits --strict-mcp-config \
      --tools "Bash,Read,Edit,Write,Glob,Grep" \
      --allowedTools "Read" "Edit" "Write" "Glob" "Grep" "Bash(go test *)" "Bash(go vet *)" "Bash(go build *)" "Bash(gofmt *)" \
      --settings "$settings" </dev/null >"$out/stream.jsonl" 2>"$out/stderr.log") || code=$?

  seconds=$(( $(date +%s) - run_started ))

  # Judge a copy: the run's own tests are replaced by the hidden one.
  cp -R "$out/work" "$out/judge"
  find "$out/judge" -name '*_test.go' -delete
  cp "$task/hidden/zz_hidden_test.go" "$out/judge/"
  verdict=fail
  if ! (cd "$out/judge" && go test -run '^$' ./... >"$out/test.log" 2>&1); then
    verdict=build-fail
  elif (cd "$out/judge" && go test -count=1 -timeout 120s . >"$out/test.log" 2>&1); then
    verdict=pass
  fi
  { echo "run=$i exit=$code test=$verdict seconds=$seconds"; python3 -I "$here/summarize.py" "$out/stream.jsonl"; } | tee -a "$summary"
  # A trial of one run need not start in a fresh window.
  if ! python3 -I "$here/meter.py" "$dir" >"$out/meter.txt" && [ "$runs" -gt 1 ]; then
    tee -a "$summary" <"$out/meter.txt"
    echo "block void: stopped after run $i" | tee -a "$summary"
    exit 3
  fi
  cat "$out/meter.txt" | tee -a "$summary"
  i=$((i + 1))
done

echo "end=$(date) elapsed=$(( $(date +%s) - started ))s" | tee -a "$summary"
